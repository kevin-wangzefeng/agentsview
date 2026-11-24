from contextlib import closing
import hashlib
import fcntl
import json
import os
from pathlib import Path
import sqlite3
import tempfile
import unittest
from unittest.mock import patch

import migrate_local_machine_alias as migration


class MigrationTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.config = self.root / "config.toml"
        self.config.write_text('local_machine_alias = "laptop-a"\n')
        self.db = self.root / "sessions.db"
        self.vectors = self.root / "vectors.db"
        self.backup = self.root / "backup"
        with closing(sqlite3.connect(self.db)) as conn, conn:
            conn.executescript("""
                PRAGMA user_version=167;
                PRAGMA foreign_keys=ON;
                CREATE TABLE pg_sync_state(key TEXT PRIMARY KEY,value TEXT NOT NULL);
                INSERT INTO pg_sync_state VALUES('artifact_local_installation_id','installation-a');
                CREATE TABLE archive_metadata(key TEXT PRIMARY KEY,value TEXT);
                INSERT INTO archive_metadata VALUES('database_id','old-generation');
                INSERT INTO archive_metadata VALUES('archive_id','stable-logical-archive');
                CREATE TABLE sessions(id TEXT PRIMARY KEY,machine TEXT NOT NULL,
                    parent_session_id TEXT,source_session_id TEXT NOT NULL);
                CREATE TABLE messages(id INTEGER PRIMARY KEY,session_id TEXT REFERENCES sessions(id),
                    ordinal INTEGER,content TEXT,source_uuid TEXT);
                CREATE TABLE pinned_messages(id INTEGER PRIMARY KEY,session_id TEXT REFERENCES sessions(id),
                    message_id INTEGER NOT NULL REFERENCES messages(id),ordinal INTEGER NOT NULL,note TEXT);
                CREATE TABLE tool_calls(id INTEGER PRIMARY KEY,session_id TEXT REFERENCES sessions(id),
                    message_id INTEGER NOT NULL REFERENCES messages(id),tool_use_id TEXT,
                    call_index INTEGER,subagent_session_id TEXT);
                CREATE TABLE tool_result_events(id INTEGER PRIMARY KEY,session_id TEXT REFERENCES sessions(id),
                    tool_call_message_ordinal INTEGER NOT NULL,call_index INTEGER NOT NULL,tool_use_id TEXT,
                    agent_id TEXT,subagent_session_id TEXT,content TEXT NOT NULL,event_index INTEGER NOT NULL);
                CREATE TABLE excluded_sessions(id TEXT PRIMARY KEY);
                CREATE TABLE archive_session_provenance(session_id TEXT REFERENCES sessions(id),native_session_id TEXT);
                CREATE TABLE future_references(link TEXT REFERENCES sessions(id),note TEXT);
                CREATE TABLE parser_checkpoint_blobs(session_id TEXT PRIMARY KEY,cursor BLOB);
                CREATE TABLE insights(id INTEGER PRIMARY KEY,content TEXT,provenance_json TEXT,structured_json TEXT);
                CREATE TABLE audit(value INTEGER);
                INSERT INTO audit VALUES(0);
                CREATE TRIGGER count_update AFTER UPDATE ON messages BEGIN UPDATE audit SET value=value+1; END;
                INSERT INTO sessions VALUES('codex:parent','installation-a',NULL,'raw-parent');
                INSERT INTO sessions VALUES('codex:child','local','codex:parent','codex:parent');
                INSERT INTO sessions VALUES('server-a~hermes:remote','server-a',NULL,'native-remote');
                INSERT INTO messages VALUES(78,'codex:parent',5,'tool call','parent-uuid');
                INSERT INTO messages VALUES(79,'codex:child',98,'original agentsview://sessions/codex%3Aparent?msg=0','uuid');
                INSERT INTO pinned_messages VALUES(1,'codex:child',79,98,'Follow up on the child response.');
                INSERT INTO tool_calls VALUES(2,'codex:parent',78,'call_wait',0,'codex:child');
                INSERT INTO tool_result_events VALUES(3,'codex:parent',5,0,'call_wait','child','codex:child','done',0);
                INSERT INTO excluded_sessions VALUES('codex:missing');
                INSERT INTO archive_session_provenance VALUES('codex:child','codex:parent');
                INSERT INTO future_references VALUES('codex:child','retained');
                INSERT INTO parser_checkpoint_blobs VALUES('codex:child',x'000102');
                INSERT INTO insights VALUES(1,'see agentsview://sessions/codex%3Achild?msg=98',
                    '{"session_ids":["codex:child"],"native_session_id":"codex:parent"}',NULL);
            """)
        with closing(sqlite3.connect(self.vectors)) as conn, conn:
            conn.executescript("""
                CREATE TABLE vector_messages(doc_key TEXT PRIMARY KEY,session_id TEXT,ordinal INTEGER,content TEXT,content_hash TEXT);
                CREATE TABLE message_vectors_chunks(ordinal INTEGER,doc_key TEXT,vec_rowid INTEGER,PRIMARY KEY(ordinal,doc_key));
                CREATE TABLE message_vectors_stamps(ordinal INTEGER,doc_key TEXT,revision TEXT,PRIMARY KEY(ordinal,doc_key));
                CREATE TABLE message_vectors_v1_vector_chunks00(rowid INTEGER PRIMARY KEY,vectors BLOB);
                INSERT INTO vector_messages VALUES('u:codex%3Achild:uuid','codex:child',98,'retained content','hash');
                INSERT INTO message_vectors_chunks VALUES(1,'u:codex%3Achild:uuid',42);
                INSERT INTO message_vectors_stamps VALUES(1,'u:codex%3Achild:uuid','hash');
                INSERT INTO message_vectors_v1_vector_chunks00 VALUES(42,x'0001020304');
            """)

    def apply(self):
        return migration.migrate(self.config, apply=True, backup_dir=self.backup)

    def test_dry_run_does_not_write_any_file(self):
        paths = list(self.root.iterdir())
        before = {p.name: hashlib.sha256(p.read_bytes()).digest() for p in paths}
        report = migration.migrate(self.config)
        self.assertEqual(report["sessions_to_rename"], 2)
        self.assertEqual(report["vector_keys_to_rename"], 1)
        self.assertEqual(before, {p.name: hashlib.sha256(p.read_bytes()).digest() for p in self.root.iterdir()})

    def test_migrates_all_references_without_reparsing_or_reembedding(self):
        report = self.apply()
        self.assertEqual(report["status"], "applied")
        with closing(sqlite3.connect(self.db)) as conn, conn:
            self.assertEqual(conn.execute("SELECT id,ordinal,content,source_uuid FROM messages WHERE id=79").fetchall(),
                             [(79, 98, "original agentsview://sessions/codex%3Aparent?msg=0", "uuid")])
            self.assertEqual(conn.execute("SELECT session_id FROM messages WHERE id=79").fetchone()[0], "laptop-a~codex:child")
            self.assertEqual(conn.execute("SELECT parent_session_id,source_session_id FROM sessions WHERE id='laptop-a~codex:child'").fetchone(),
                             ("laptop-a~codex:parent", "codex:parent"))
            self.assertEqual(conn.execute("SELECT id,session_id,message_id,ordinal,note FROM pinned_messages").fetchall(),
                             [(1, "laptop-a~codex:child", 79, 98, "Follow up on the child response.")])
            self.assertEqual(conn.execute("SELECT id,session_id,message_id,tool_use_id,call_index,subagent_session_id FROM tool_calls").fetchall(),
                             [(2, "laptop-a~codex:parent", 78, "call_wait", 0, "laptop-a~codex:child")])
            self.assertEqual(conn.execute("""
                SELECT id,session_id,tool_call_message_ordinal,call_index,tool_use_id,
                       agent_id,subagent_session_id,content,event_index FROM tool_result_events
            """).fetchall(), [(3, "laptop-a~codex:parent", 5, 0, "call_wait", "child", "laptop-a~codex:child", "done", 0)])
            self.assertEqual(conn.execute("SELECT native_session_id FROM archive_session_provenance").fetchone()[0], "codex:parent")
            self.assertEqual(conn.execute("SELECT link FROM future_references").fetchone()[0], "laptop-a~codex:child")
            self.assertEqual(conn.execute("SELECT cursor FROM parser_checkpoint_blobs").fetchone()[0], bytes([0, 1, 2]))
            self.assertEqual(conn.execute("SELECT id FROM excluded_sessions").fetchone()[0], "laptop-a~codex:missing")
            body, metadata = conn.execute("SELECT content,provenance_json FROM insights").fetchone()
            self.assertIn("laptop-a~codex%3Achild?msg=98", body)
            self.assertEqual(json.loads(metadata), {"session_ids": ["laptop-a~codex:child"], "native_session_id": "codex:parent"})
            self.assertEqual(conn.execute("SELECT value FROM audit").fetchone()[0], 0)
            conn.execute("UPDATE messages SET content='new content' WHERE id=79")
            self.assertEqual(conn.execute("SELECT value FROM audit").fetchone()[0], 1)
            self.assertEqual(conn.execute("PRAGMA foreign_key_check").fetchall(), [])
            self.assertNotEqual(conn.execute("SELECT value FROM archive_metadata WHERE key='database_id'").fetchone()[0], "old-generation")
            self.assertEqual(conn.execute("SELECT value FROM archive_metadata WHERE key='archive_id'").fetchone()[0], "stable-logical-archive")
        with closing(sqlite3.connect(self.vectors)) as conn, conn:
            self.assertEqual(conn.execute("SELECT session_id,content_hash FROM vector_messages").fetchone(), ("laptop-a~codex:child", "hash"))
            self.assertEqual(conn.execute("SELECT doc_key,vec_rowid FROM message_vectors_chunks").fetchone(), ("u:laptop-a~codex%3Achild:uuid", 42))
            self.assertEqual(conn.execute("SELECT vectors FROM message_vectors_v1_vector_chunks00").fetchone()[0], bytes([0, 1, 2, 3, 4]))
        with closing(sqlite3.connect(self.backup / "sessions.db")) as conn, conn:
            self.assertEqual(conn.execute("SELECT session_id FROM messages WHERE id=79").fetchone()[0], "codex:child")
        self.assertTrue((self.backup / "applied-report.json").exists())
        self.assertEqual(migration.migrate(self.config)["id_map"], {})

    def test_version_185_is_refused_without_writes(self):
        with closing(sqlite3.connect(self.db)) as conn, conn:
            conn.execute("PRAGMA user_version=185")
        paths = (self.db, self.vectors, self.config)
        before = {path: hashlib.sha256(path.read_bytes()).digest() for path in paths}
        with self.assertRaisesRegex(migration.MigrationError, "Unaudited archive version"):
            self.apply()
        self.assertEqual(before, {path: hashlib.sha256(path.read_bytes()).digest() for path in paths})
        self.assertFalse(self.backup.exists())

    def test_vector_failure_rolls_back_archive_and_restores_triggers(self):
        with patch.object(migration, "update_vectors", side_effect=migration.MigrationError("injected failure")):
            with self.assertRaisesRegex(migration.MigrationError, "injected"):
                self.apply()
        with closing(sqlite3.connect(self.db)) as conn, conn:
            self.assertEqual(conn.execute("SELECT session_id FROM messages WHERE id=79").fetchone()[0], "codex:child")
            self.assertEqual(migration.state(conn, "local_machine_alias"), "")
            self.assertIsNotNone(conn.execute("SELECT name FROM sqlite_master WHERE name='count_update'").fetchone())
        self.assertFalse((self.backup / "applied-report.json").exists())

    def test_collision_and_foreign_ownership_are_rejected(self):
        with closing(sqlite3.connect(self.db)) as conn, conn:
            conn.execute("INSERT INTO sessions VALUES('laptop-a~codex:child','local',NULL,'native')")
        with self.assertRaisesRegex(migration.MigrationError, "collision"):
            migration.migrate(self.config)
        self.assertFalse(self.backup.exists())
        with closing(sqlite3.connect(self.db)) as conn, conn:
            conn.execute("DELETE FROM sessions WHERE id='laptop-a~codex:child'")
            conn.execute("UPDATE sessions SET machine='unknown-host' WHERE id='codex:child'")
        with self.assertRaisesRegex(migration.MigrationError, "unknown ownership"):
            migration.migrate(self.config)

    def test_live_daemon_refused_even_when_writer_lock_is_free(self):
        (self.root / f"daemon.{os.getpid()}.json").write_text("{}")
        with self.assertRaisesRegex(migration.MigrationError, "daemon is still running"):
            self.apply()
        self.assertFalse(self.backup.exists())

    def test_writer_lock_and_published_origin_conflicts_are_rejected(self):
        with (self.root / "db.write.lock").open("wb") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            with self.assertRaisesRegex(migration.MigrationError, "writer is active"):
                self.apply()
        with closing(sqlite3.connect(self.db)) as conn, conn:
            conn.execute("INSERT INTO pg_sync_state VALUES('artifact_origin_id','old-origin')")
            conn.execute("CREATE TABLE artifact_publications(origin TEXT,session_id TEXT)")
            conn.execute("INSERT INTO artifact_publications VALUES('old-origin','codex:child')")
        with self.assertRaisesRegex(migration.MigrationError, "immutable publications"):
            migration.migrate(self.config)

    def test_invalid_or_changed_alias_refused(self):
        self.config.write_text('local_machine_alias = "local"\n')
        with self.assertRaises(migration.MigrationError):
            migration.migrate(self.config)
        self.config.write_text('local_machine_alias = "laptop-a"\n')
        self.apply()
        self.config.write_text('local_machine_alias = "server-a"\n')
        with self.assertRaisesRegex(migration.MigrationError, "another alias"):
            migration.migrate(self.config)

    def test_uninitialized_archive_is_not_created(self):
        absent = self.root / "not-created.db"
        report = migration.migrate(self.config, absent)
        self.assertEqual(report["status"], "uninitialized")
        self.assertFalse(absent.exists())

    def test_wal_mode_is_restored_for_both_databases(self):
        for path in (self.db, self.vectors):
            with closing(sqlite3.connect(path)) as conn, conn:
                conn.execute("PRAGMA journal_mode=WAL")
        self.apply()
        for path in (self.db, self.vectors):
            with closing(sqlite3.connect(path)) as conn, conn:
                self.assertEqual(conn.execute("PRAGMA journal_mode").fetchone()[0], "wal")

    def test_link_rewrite_preserves_message_query_and_foreign_links(self):
        text = "[source](agentsview://sessions/codex%3Achild?msg=98#anchor) " \
               "agentsview://sessions/server-a~hermes%3Ax?msg=1"
        rewritten = migration.rewrite_links(text, {"codex:child": "laptop-a~codex:child"})
        self.assertIn("laptop-a~codex%3Achild?msg=98#anchor", rewritten)
        self.assertIn("server-a~hermes%3Ax?msg=1", rewritten)
        self.assertEqual(migration.rewrite_links(rewritten, {"codex:child": "laptop-a~codex:child"}), rewritten)


if __name__ == "__main__":
    unittest.main()
