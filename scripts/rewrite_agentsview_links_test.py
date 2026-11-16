import json
from pathlib import Path
import tempfile
import unittest

from migrate_local_machine_alias import MigrationError
from rewrite_agentsview_links import load_maps, rewrite


class CitationTests(unittest.TestCase):
    def test_preview_apply_and_repeated_run(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            notes = root / "notes"
            notes.mkdir()
            path = notes / "memory.md"
            original = "[source](agentsview://sessions/chatgpt%3Atest?msg=79)\n"
            path.write_text(original)
            mapping = {"chatgpt:test": "laptop-a~chatgpt:test"}
            self.assertEqual(rewrite([notes], mapping)["files_to_change"], 1)
            self.assertEqual(path.read_text(), original)
            report = rewrite([notes], mapping, True, root / "backup")
            self.assertEqual(report["status"], "applied")
            self.assertEqual(path.read_text(), "[source](agentsview://sessions/laptop-a~chatgpt%3Atest?msg=79)\n")
            self.assertEqual((root / "backup/000000.md").read_text(), original)
            self.assertEqual(rewrite([notes], mapping)["files_to_change"], 0)

    def test_cross_machine_map_ambiguity_is_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            paths = []
            for index, alias in enumerate(("laptop-a", "server-a")):
                path = Path(temporary) / f"{index}.json"
                path.write_text(json.dumps({"schema_version": 1, "id_scheme": "source-alias-v1",
                                            "id_map": {"codex:shared": alias + "~codex:shared"}}))
                paths.append(path)
            with self.assertRaisesRegex(MigrationError, "disagree"):
                load_maps(paths)


if __name__ == "__main__":
    unittest.main()
