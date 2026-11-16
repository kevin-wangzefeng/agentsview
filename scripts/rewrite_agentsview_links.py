#!/usr/bin/env python3
"""Rewrite Markdown citations from explicit migration maps; dry-run by default."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import stat
import sys
import tempfile

from migrate_local_machine_alias import MigrationError, require, rewrite_links, write_json


def load_maps(paths):
    result = {}
    for path in paths:
        value = json.loads(Path(path).read_text())
        require(value.get("schema_version") == 1 and value.get("id_scheme") == "source-alias-v1",
                "Unsupported identity map")
        mapping = value.get("id_map")
        require(isinstance(mapping, dict), "Missing id_map")
        for old, new in mapping.items():
            require(isinstance(old, str) and isinstance(new, str) and "~" in new,
                    "Invalid identity map entry")
            require(old not in result or result[old] == new,
                    "Identity maps disagree on one old ID; select that citation's source explicitly")
            result[old] = new
    return result


def rewrite(paths, mapping, apply=False, backup_dir=None):
    selected = set()
    roots = []
    for raw in paths:
        path = Path(raw).expanduser().absolute()
        require(not path.is_symlink(), "Symlink inputs are not supported")
        require(path.exists(), "Input path does not exist")
        roots.append(path)
        if path.is_dir():
            selected.update(p for p in path.rglob("*.md") if ".git" not in p.parts)
        else:
            require(path.suffix.lower() == ".md", "Select Markdown files or directories")
            selected.add(path)
    edits = []
    for path in sorted(selected):
        require(not path.is_symlink(), "Symlink Markdown files are not supported")
        old = path.read_bytes()
        text = old.decode("utf-8")
        new = rewrite_links(text, mapping).encode("utf-8")
        if new != old:
            edits.append((path, old, new))
    report = {"status": "planned", "files_scanned": len(selected), "files_to_change": len(edits)}
    if not apply or not edits:
        return report
    require(backup_dir is not None, "--apply requires a new --backup-dir")
    backup_dir = Path(backup_dir).expanduser().absolute()
    require(all(not backup_dir.is_relative_to(root) for root in roots if root.is_dir()),
            "Place the backup directory outside selected Markdown directories")
    backup_dir.mkdir(mode=0o700, parents=True, exist_ok=False)
    records = []
    for index, (path, old, new) in enumerate(edits):
        saved = backup_dir / f"{index:06d}.md"
        with saved.open("xb") as output:
            os.chmod(saved, 0o600)
            output.write(old)
            output.flush()
            os.fsync(output.fileno())
        records.append({"path": str(path), "backup": saved.name,
                        "before_sha256": hashlib.sha256(old).hexdigest(),
                        "after_sha256": hashlib.sha256(new).hexdigest()})
    write_json(backup_dir / "prepared-report.json", {**report, "files": records})
    require(all(path.read_bytes() == old for path, old, _ in edits),
            "A Markdown file changed during preparation; no citations rewritten")
    for path, old, new in edits:
        require(path.read_bytes() == old, "A Markdown file changed; consult backups for partial progress")
        temporary = None
        try:
            with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as output:
                temporary = Path(output.name)
                os.fchmod(output.fileno(), stat.S_IMODE(path.stat().st_mode))
                output.write(new)
                output.flush()
                os.fsync(output.fileno())
            os.replace(temporary, path)
        finally:
            if temporary is not None and temporary.exists():
                temporary.unlink()
    report["status"] = "applied"
    write_json(backup_dir / "applied-report.json", {**report, "files": records})
    return report


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--map", required=True, action="append", type=Path, dest="maps")
    parser.add_argument("--apply", action="store_true")
    parser.add_argument("--backup-dir", type=Path)
    parser.add_argument("paths", nargs="+", type=Path)
    args = parser.parse_args(argv)
    try:
        print(json.dumps(rewrite(args.paths, load_maps(args.maps), args.apply, args.backup_dir), indent=2))
        return 0
    except (MigrationError, OSError, ValueError) as exc:
        print(f"Citation rewrite stopped: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
