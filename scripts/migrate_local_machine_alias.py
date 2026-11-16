#!/usr/bin/env python3
"""Qualify existing local archive IDs. Python 3.11+, macOS/Linux; dry-run by default."""

import argparse
from contextlib import contextmanager, ExitStack, closing
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import sqlite3
import sys
import tomllib
import uuid
from urllib.parse import quote, unquote


class MigrationError(Exception):
    pass


LINK = re.compile(r"agentsview://sessions/([^\s?\#\)\]\}>\"'`]+)")
JSON_REFERENCES = (("insights", "provenance_json"), ("insights", "structured_json"),
                   ("codex_fork_state", "state_json"))


def rewrite_links(text, mapping):
    def replace(match):
        sid = unquote(match[1])
        return "agentsview://sessions/" + quote(mapping[sid], safe="~") if sid in mapping else match[0]
    return LINK.sub(replace, text)


def rewrite_metadata(value, mapping, key=""):
    if isinstance(value, dict):
        return {k: rewrite_metadata(v, mapping, k) for k, v in value.items()}
    if isinstance(value, list):
        return [rewrite_metadata(v, mapping, key) for v in value]
    if isinstance(value, str):
        if key in ("session_id", "session_ids", "source_session_id", "source_session_ids",
                   "parent_session_id", "subagent_session_id", "imported_session_id",
                   "sessionId", "sessionIds"):
            return mapping.get(value, rewrite_links(value, mapping))
        return rewrite_links(value, mapping)
    return value


def require(condition, message):
    if not condition:
        raise MigrationError(message)


def ident(value):
    return '"' + value.replace('"', '""') + '"'


def read_config(path):
    path = Path(path).expanduser().resolve()
    config = tomllib.loads(path.read_text())
    alias = config.get("local_machine_alias")
    require(isinstance(alias, str) and alias != "local" and re.fullmatch(
        r"[a-z0-9](?:[a-z0-9-]{0,126}[a-z0-9])?", alias),
        "Set a valid local_machine_alias in the selected config file first")
    return alias


def open_ro(path):
    return sqlite3.connect(Path(path).resolve().as_uri() + "?mode=ro", uri=True, timeout=1)


def tables(conn, schema="main"):
    # Virtual and shadow tables do not hold canonical session references.
    return {name: sql for name, sql in conn.execute(
        f"SELECT name,sql FROM {schema}.sqlite_master WHERE type='table' "
        "AND name NOT LIKE 'sqlite_%' AND sql IS NOT NULL")}


def columns(conn, table, schema="main"):
    return [row[1] for row in conn.execute(f"PRAGMA {schema}.table_info({ident(table)})")]


def state(conn, key):
    row = conn.execute("SELECT value FROM pg_sync_state WHERE key=?", (key,)).fetchone()
    return row[0] if row else ""


def reference_columns(conn):
    refs = []
    for table, sql in tables(conn).items():
        if "VIRTUAL TABLE" in sql.upper():
            continue
        for column in columns(conn, table):
            # sessions.source_session_id is the provider's raw source key, not
            # a reference to sessions.id. The recall column of that name is a FK.
            if column == "native_session_id" or (table, column) == ("sessions", "source_session_id"):
                continue
            if column == "session_id" or column.endswith("_session_id") or (
                column == "id" and table in ("sessions", "excluded_sessions")
            ):
                refs.append((table, column))
        for fk in conn.execute(f"PRAGMA foreign_key_list({ident(table)})"):
            if fk[2] == "sessions" and fk[4] == "id" and (table, fk[3]) not in refs:
                refs.append((table, fk[3]))
    return sorted(set(refs))


def check_integrity(conn, schema="main"):
    require(conn.execute(f"PRAGMA {schema}.quick_check").fetchall() == [("ok",)],
            f"{schema}: SQLite integrity check failed")
    require(not conn.execute(f"PRAGMA {schema}.foreign_key_check").fetchall(),
            f"{schema}: foreign-key violations; repair before migration")


def plan(conn, alias):
    require({"sessions", "messages", "pg_sync_state"} <= tables(conn).keys(),
            "Unsupported archive schema")
    version = conn.execute("PRAGMA user_version").fetchone()[0]
    require(version < (1 << 20),
            "Archive-only replicas require a source-specific identity plan")
    require(version in (146, 167), "Unaudited archive version; review its reference schema before migration")
    recorded = state(conn, "local_machine_alias")
    require(not recorded or recorded == alias, "Archive is bound to another alias")
    owners = {"", "local", state(conn, "artifact_local_installation_id"),
              state(conn, "artifact_local_machine_name")}
    rows = conn.execute("SELECT id,machine FROM sessions").fetchall()
    require(all("~" in sid or machine in owners for sid, machine in rows),
            "Unqualified sessions have unknown ownership; adopt the intended source explicitly first")
    require(all(not sid.startswith(alias + "~") or machine in owners for sid, machine in rows),
            "Selected alias already belongs to foreign sessions")
    refs = reference_columns(conn)
    native = {sid for sid, _ in rows if "~" not in sid}
    # Include retained exclusions and orphan references. Qualified peer IDs stay
    # untouched. Preserve links to missing parents without inventing new rows.
    for table, column in refs:
        native.update(row[0] for row in conn.execute(
            f"SELECT DISTINCT {ident(column)} FROM {ident(table)} "
            f"WHERE {ident(column)} IS NOT NULL AND {ident(column)}!='' "
            f"AND instr({ident(column)},'~')=0"))
    mapping = {sid: alias + "~" + sid for sid in sorted(native)}
    existing = {sid for sid, _ in rows}
    require(not existing.intersection(mapping.values()),
            "Target session ID collision; migration will not merge or delete sessions")
    origin = state(conn, "artifact_origin_id")
    if origin and origin != alias:
        catalog = tables(conn)
        for table in ("artifact_publications", "artifact_checkpoint_heads", "artifact_checkpoint_floors"):
            if table in catalog:
                require(not conn.execute(f"SELECT 1 FROM {ident(table)} WHERE origin=? LIMIT 1",
                                         (origin,)).fetchone(),
                        "Published artifact origin differs from alias; immutable publications need a separate plan")
    return {"schema_version": 1, "id_scheme": "source-alias-v1", "local_machine_alias": alias,
            "sessions_to_rename": sum(sid in mapping for sid, _ in rows),
            "sessions_retained": sum(sid not in mapping for sid, _ in rows),
            "reference_columns": len(refs), "id_map": mapping}


def frozen_fingerprint(conn, refs, schema="main"):
    """Fingerprint immutable values without reading transcript text into logs."""
    by_table = {}
    for table, column in refs:
        by_table.setdefault(table, set()).add(column)
    fingerprints = {}
    for table, excluded in by_table.items():
        selected = [col for col in columns(conn, table, schema) if col not in excluded]
        expression = ",".join(map(ident, selected)) or "1"
        # A multiset tolerates physical row reordering in WITHOUT ROWID tables.
        hashes = []
        for row in conn.execute(f"SELECT {expression} FROM {schema}.{ident(table)}"):
            h = hashlib.sha256()
            for value in row:
                data = value if isinstance(value, bytes) else repr(value).encode()
                h.update(len(data).to_bytes(8, "big"))
                h.update(data)
            hashes.append(h.digest())
        fingerprints[table] = (len(hashes), hashlib.sha256(b"".join(sorted(hashes))).hexdigest())
    return fingerprints


def escape_doc_key(value):
    return value.replace("%", "%25").replace(":", "%3A").replace("#", "%23")


def vector_map(conn, mapping, schema="main"):
    catalog = tables(conn, schema)
    require("vector_messages" in catalog, "Unsupported vectors database layout")
    result = {}
    for table, sql in catalog.items():
        if "VIRTUAL TABLE" in sql.upper() or "doc_key" not in columns(conn, table, schema):
            continue
        for key, in conn.execute(f"SELECT DISTINCT doc_key FROM {schema}.{ident(table)}"):
            parts = key.split(":", 2)
            if len(parts) == 3 and parts[0] in ("u", "o", "r", "ro"):
                sid = unquote(parts[1])
                if sid in mapping:
                    result[key] = parts[0] + ":" + escape_doc_key(mapping[sid]) + ":" + parts[2]
    return result


def populate_map(conn, table, mapping):
    conn.execute(f"CREATE TEMP TABLE {table}(old TEXT PRIMARY KEY,new TEXT UNIQUE NOT NULL)")
    conn.executemany(f"INSERT INTO {table} VALUES (?,?)", mapping.items())


def update_reference(conn, table, column, mapping_table="identity_map", schema="main"):
    conn.execute(f"UPDATE {schema}.{ident(table)} SET {ident(column)}="
                 f"(SELECT new FROM {mapping_table} WHERE old={ident(column)}) "
                 f"WHERE {ident(column)} IN (SELECT old FROM {mapping_table})")


def update_archive(conn, alias, mapping):
    refs = reference_columns(conn)
    before = frozen_fingerprint(conn, refs)
    triggers = conn.execute("SELECT name,sql FROM sqlite_master WHERE type='trigger'").fetchall()
    # Prevent ID-only changes from regenerating usage generations, timestamps,
    # artifact queues or export journals. DDL and all updates share one transaction.
    for name, _ in triggers:
        conn.execute(f"DROP TRIGGER {ident(name)}")
    populate_map(conn, "identity_map", mapping)
    for table, column in refs:
        update_reference(conn, table, column)
    require(before == frozen_fingerprint(conn, refs), "Immutable archive data changed; rolling back")
    catalog = tables(conn)
    for table, column in JSON_REFERENCES:
        if table not in catalog or column not in columns(conn, table):
            continue
        for rowid, text in conn.execute(f"SELECT rowid,{ident(column)} FROM {ident(table)} "
                                        f"WHERE {ident(column)} IS NOT NULL AND {ident(column)}!=''").fetchall():
            value = json.loads(text)
            rewritten = rewrite_metadata(value, mapping)
            if rewritten != value:
                conn.execute(f"UPDATE {ident(table)} SET {ident(column)}=? WHERE rowid=?",
                             (json.dumps(rewritten, ensure_ascii=False), rowid))
    # Insight bodies are generated citations; original messages and recall bodies
    # remain byte-for-byte unchanged. Their vector content hashes stay valid.
    if "insights" in catalog and "content" in columns(conn, "insights"):
        for rowid, text in conn.execute("SELECT rowid,content FROM insights WHERE content LIKE '%agentsview://sessions/%'").fetchall():
            rewritten = rewrite_links(text, mapping)
            if rewritten != text:
                conn.execute("UPDATE insights SET content=? WHERE rowid=?", (rewritten, rowid))
    for _, sql in triggers:
        conn.execute(sql)
    conn.execute("INSERT INTO pg_sync_state(key,value) VALUES ('local_machine_alias',?) "
                 "ON CONFLICT(key) DO UPDATE SET value=excluded.value", (alias,))
    if state(conn, "artifact_origin_id"):
        conn.execute("UPDATE pg_sync_state SET value=? WHERE key='artifact_origin_id'", (alias,))
    if mapping and "archive_metadata" in catalog:
        # Replica cursors use this physical generation to trigger a full
        # republish, including removal of rows under the former IDs.
        conn.execute("UPDATE archive_metadata SET value=? WHERE key='database_id'", (str(uuid.uuid4()),))
    return refs


def update_vectors(conn, mapping, doc_map):
    catalog = tables(conn, "vectors")
    refs = [(table, "doc_key") for table, sql in catalog.items()
            if "VIRTUAL TABLE" not in sql.upper() and "doc_key" in columns(conn, table, "vectors")]
    refs.append(("vector_messages", "session_id"))
    before = frozen_fingerprint(conn, refs, "vectors")
    populate_map(conn, "doc_map", doc_map)
    for table, column in refs:
        update_reference(conn, table, column,
                         "doc_map" if column == "doc_key" else "identity_map", "vectors")
    require(before == frozen_fingerprint(conn, refs, "vectors"),
            "Vector values changed; rolling back")


def refuse_live_daemon(directory):
    for record in [*directory.glob("daemon.*.json"), directory / "daemon.lock"]:
        if not record.is_file() or not record.stat().st_size:
            continue
        match = re.fullmatch(r"daemon\.(\d+)\.json", record.name)
        try:
            legacy = None if match else json.loads(record.read_text())
            pid = int(match[1]) if match else int(legacy.get("pid", 0) if isinstance(legacy, dict) else legacy)
            require(pid > 0, "Invalid daemon PID record")
            os.kill(pid, 0)
        except ProcessLookupError:
            continue
        except (ValueError, PermissionError):
            raise MigrationError("Cannot establish that daemon record is stale; stop and inspect the service")
        raise MigrationError("A daemon is still running; stop the service before applying migration")


@contextmanager
def writer_locks(directory):
    with ExitStack() as stack:
        for name in ("serve.background.lock", "daemon.lock", "db.write.lock", "vectors.write.lock"):
            path = directory / name
            require(not path.is_symlink(), "Symlink lock paths are not supported")
            stream = stack.enter_context(path.open("a+b"))
            try:
                fcntl.flock(stream, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError as exc:
                raise MigrationError("An archive writer is active; stop it before migration") from exc
        refuse_live_daemon(directory)
        yield


def write_json(path, value):
    with path.open("x", encoding="utf-8") as output:
        os.chmod(path, 0o600)
        json.dump(value, output, ensure_ascii=False, indent=2, sort_keys=True)
        output.write("\n")
        output.flush()
        os.fsync(output.fileno())


def backup_database(source, target):
    with closing(open_ro(source)) as incoming, closing(sqlite3.connect(target)) as output:
        incoming.backup(output)
    os.chmod(target, 0o600)


def migrate(config, database=None, apply=False, backup_dir=None, vectors=None):
    config = Path(config).expanduser().resolve()
    alias = read_config(config)
    database = Path(database).expanduser().resolve() if database else config.parent / "sessions.db"
    vectors = Path(vectors).expanduser().resolve() if vectors else database.parent / "vectors.db"
    require(not vectors.exists() or vectors.parent == database.parent,
            "Archive and vector database must share a directory for atomic migration")
    if not database.exists():
        return {"status": "uninitialized", "local_machine_alias": alias, "sessions_to_rename": 0}
    with closing(open_ro(database)) as conn:
        conn.execute("BEGIN")
        check_integrity(conn)
        report = plan(conn, alias)
        report["status"] = "planned"
        if vectors.exists():
            with closing(open_ro(vectors)) as vec:
                report["vector_keys_to_rename"] = len(vector_map(vec, report["id_map"]))
    if not apply:
        return report
    require(backup_dir is not None, "--apply requires a new --backup-dir")
    backup_dir = Path(backup_dir).expanduser().absolute()
    with writer_locks(database.parent):
        # Replan under application locks, then acquire SQLite write ownership.
        with closing(sqlite3.connect(database, isolation_level=None, timeout=1)) as conn:
            conn.execute("PRAGMA foreign_keys=ON")
            old_modes = {"main": conn.execute("PRAGMA journal_mode").fetchone()[0]}
            committed = False
            attached = False
            if vectors.exists():
                conn.execute("ATTACH DATABASE ? AS vectors", (str(vectors),))
                attached = True
                old_modes["vectors"] = conn.execute("PRAGMA vectors.journal_mode").fetchone()[0]
            try:
                # SQLite super-journal provides one crash-atomic commit across
                # archive + vectors. WAL cannot provide this guarantee.
                for schema in old_modes:
                    mode = conn.execute(f"PRAGMA {schema}.journal_mode=DELETE").fetchone()[0]
                    require(mode == "delete", "Cannot acquire offline rollback-journal mode")
                    conn.execute(f"PRAGMA {schema}.synchronous=FULL")
                conn.execute("BEGIN EXCLUSIVE")
                conn.execute("PRAGMA defer_foreign_keys=ON")
                check_integrity(conn)
                report = plan(conn, alias)
                doc_map = vector_map(conn, report["id_map"], "vectors") if attached else {}
                backup_dir.mkdir(mode=0o700, parents=True, exist_ok=False)
                # App locks stay held during backup. Detect writes by programs
                # that ignore them before beginning any data changes.
                versions = {s: conn.execute(f"PRAGMA {s}.data_version").fetchone()[0] for s in old_modes}
                conn.execute("ROLLBACK")
                backup_database(database, backup_dir / "sessions.db")
                if attached:
                    backup_database(vectors, backup_dir / "vectors.db")
                shutil.copyfile(config, backup_dir / "config.toml")
                os.chmod(backup_dir / "config.toml", 0o600)
                for name in ("telemetry-install-id", "telemetry-install-created"):
                    source = database.parent / name
                    if source.exists():
                        shutil.copyfile(source, backup_dir / name)
                        os.chmod(backup_dir / name, 0o600)
                write_json(backup_dir / "id-map.json", report)
                conn.execute("BEGIN EXCLUSIVE")
                conn.execute("PRAGMA defer_foreign_keys=ON")
                require(all(v == conn.execute(f"PRAGMA {s}.data_version").fetchone()[0]
                            for s, v in versions.items()),
                        "Data changed during backup; retry with all writers stopped")
                require(report == plan(conn, alias), "Archive identity changed during backup")
                require(not attached or doc_map == vector_map(conn, report["id_map"], "vectors"),
                        "Vector identity changed during backup")
                update_archive(conn, alias, report["id_map"])
                if attached:
                    update_vectors(conn, report["id_map"], doc_map)
                check_integrity(conn)
                # Unknown vec0 virtual tables are left untouched. All ordinary
                # metadata and document stamps are covered by fingerprints.
                report["status"] = "applied"
                report["vector_keys_to_rename"] = len(doc_map)
                write_json(backup_dir / "prepared-report.json", report)
                conn.execute("COMMIT")
                committed = True
            except BaseException:
                if conn.in_transaction:
                    conn.execute("ROLLBACK")
                raise
            finally:
                for schema, mode in old_modes.items():
                    try:
                        conn.execute(f"PRAGMA {schema}.journal_mode={mode}")
                    except sqlite3.Error:
                        if committed:
                            report.setdefault("warnings", []).append(f"Restore {schema} journal mode to {mode} before startup")
                        else:
                            print(f"Restore {schema} journal mode to {mode} before startup", file=sys.stderr)
    write_json(backup_dir / "applied-report.json", report)
    return report


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", required=True, type=Path, help="config file containing local_machine_alias")
    parser.add_argument("--database", type=Path, help="defaults to sessions.db beside the config")
    parser.add_argument("--vectors", type=Path, help="defaults to vectors.db beside the database")
    parser.add_argument("--apply", action="store_true", help="apply offline migration; default only reads")
    parser.add_argument("--backup-dir", type=Path, help="new private backup directory required with --apply")
    parser.add_argument("--show-map", action="store_true", help="include the full identity map in stdout")
    args = parser.parse_args(argv)
    try:
        report = migrate(args.config, args.database, args.apply, args.backup_dir, args.vectors)
        summary = {k: v for k, v in report.items() if args.show_map or k != "id_map"}
        summary["mapped_ids"] = len(report.get("id_map", {}))
        print(json.dumps(summary, indent=2, sort_keys=True))
        return 0
    except (MigrationError, OSError, sqlite3.Error, ValueError) as exc:
        print(f"Migration stopped: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
