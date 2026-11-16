# Stable local session namespaces

Set `local_machine_alias = "laptop-a"` in the archive's `config.toml` to store
local sessions as `laptop-a~<provider-session-id>`. The value is read from the
config file only, independent of `local_machine_name` and the installation ID.
Use a unique, stable source alias. Collectors must use that same alias in the
source's `remote_hosts.host`; SSH `destination` may change after a migration.
The alias follows a logical source across moves. Do not assign it to two
independent writers.

An absent setting retains upstream behavior for archives that have never
adopted a namespace. Once recorded, changing or removing it requires an explicit
migration. Existing unqualified local rows cause writable startup to refuse the
new setting rather than create duplicate sessions. Manual ChatGPT, Claude.ai,
and Gemini Apps imports apply the same namespace as filesystem sync. Their
input files retain native IDs. Source ownership and local resume capability
remain independent of whether the stored ID contains `~`.

New links use the actual qualified database ID. Old unqualified external links
must be rewritten using the migration map; they are not guessed by the router.
Changing a namespace does not change message ordinals. A destination must have
synced the session to open its link. The desktop URL handler is separate from
server installation.

## Migrate an existing archive

Use `scripts/migrate_local_machine_alias.py` with Python 3.11 or newer on
macOS or Linux. The tool reads the alias from the selected TOML file. It never
accepts an alias override on the command line. Audited archive data versions
are 146 and 167; a different version stops the migration for schema review.
An absent database is reported as uninitialized and is not created.

First prepare a configuration copy containing the intended alias. Preview the
archive without starting a writer:

```sh
python3 scripts/migrate_local_machine_alias.py \
  --config /path/to/staged/config.toml \
  --database /path/to/archive/sessions.db
```

Add `--show-map` to include old and new IDs in stdout. The vector database
defaults to `vectors.db` beside the archive; `--vectors` selects another file
in that same directory. Preview mode opens databases read-only and writes no
report or lock files.

For deployment, stop every daemon and direct writer. Install a build containing
this feature and set the same alias in the archive's actual `config.toml`.
Keep the archive's `telemetry-install-id` file: it identifies the owning
installation independently of the source alias. Run the migration as the
archive owner, before restarting the new build:

```sh
python3 scripts/migrate_local_machine_alias.py \
  --config /path/to/archive/config.toml \
  --apply --backup-dir /path/to/new-private-backup
```

The backup directory must not already exist. It receives SQLite snapshots of
both databases, the selected configuration, available installation identity
files, an ID map, and prepared/applied reports. Backups can contain private
history and configuration. Keep them outside version control. The tool takes
archive, vector, daemon, and background-start locks and refuses live daemon
records. It does not stop or start services.

Migration updates local session keys and canonical references, including
retained exclusions, absent-parent references, and foreign keys introduced by
additional tables. Remote qualified IDs stay unchanged. Unknown unqualified
ownership and target collisions stop migration; rows are never merged or
deleted. Native provider source keys and provenance IDs remain unchanged.
Selected generated insight and fork metadata references are rewritten; original
transcripts, recall bodies, parser cursor blobs, message IDs, ordinals, labels,
and timestamps are preserved. Generated insight citation links are rewritten
without changing their message query parameters.

The vector migration updates document keys and their session references,
chunk maps, stamps, and repair queues. Embedding rows and binary vectors remain
unchanged. No model is downloaded and no embedding request is made. Archive
and vector updates commit together using SQLite's rollback super-journal;
the original journal modes are restored afterward. An update failure rolls
both databases back and restores the original triggers.

The physical `database_id` generation changes when IDs change, so SQLite-based
mirror syncs republish and reconcile removed IDs. The logical archive ID and
salt stay stable. An already migrated archive produces an empty ID map when
previewed again. Never restart an older binary against migrated data: it does
not know how to namespace newly discovered local sessions.

If a published artifact origin differs from the intended alias, the tool stops.
Immutable published artifacts need a separate origin transition; changing their
recorded origin in place would break peers. Archive-only replicas also require
a separate source identity plan. Arbitrary plugin payloads and native parser
blobs are not treated as canonical ID fields. Review custom extensions before
using the tool on a different archive schema.

If applying fails, keep services stopped and inspect the reports and database
alias binding. `applied-report.json` records a completed run. A crash after
commit but before that report can be resolved by a read-only preview and the
recorded ID map. Restore both database snapshots together if reverting, using
the SQLite backup API while all services are stopped; do not overwrite a
SQLite main file while an old WAL remains. Restore configuration and identity
files consistently before resuming the previous build.

## Update citations in memory notes

New citations use the new database IDs automatically. To update existing
Markdown notes, preview the explicit paths using the migration map:

```sh
python3 scripts/rewrite_agentsview_links.py \
  --map /path/to/backup/id-map.json /path/to/notes
```

Add `--apply --backup-dir /path/to/new-citation-backup` after reviewing the
preview. Directory arguments select Markdown files recursively. File updates
are atomic individually; a directory update is not one transaction. The tool
backs up all affected originals and records their hashes before applying.
It preserves `?msg=...`, fragments, and unrelated links. Repeated runs make no
further changes. Multiple `--map` arguments combine maps from different
sources; disagreement about an old ID stops the rewrite so its origin can be
chosen explicitly. Source transcript content in SQLite is never rewritten by
this companion tool.

Run the synthetic tool regressions from the repository root:

```sh
python3 -m unittest discover -s scripts -p '*local_machine_alias_test.py'
python3 -m unittest discover -s scripts -p '*agentsview_links_test.py'
```
