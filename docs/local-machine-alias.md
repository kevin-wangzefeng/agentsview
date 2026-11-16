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
