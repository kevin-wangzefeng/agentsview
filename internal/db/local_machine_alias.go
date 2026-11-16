package db

import (
	"context"
	"fmt"
	"strings"

	"go.kenn.io/agentsview/internal/config"
)

const LocalMachineAliasStateKey = "local_machine_alias"

// ConfigureLocalMachineAlias pins the config-file namespace. Changing or removing
// it requires an explicit migration; starting a writer must never create a second
// identity for the same source session.
func (db *DB) ConfigureLocalMachineAlias(ctx context.Context, alias string) error {
	if alias != "" {
		if err := config.ValidateLocalMachineAlias(alias); err != nil {
			return err
		}
	}
	recorded, err := db.GetSyncState(ctx, LocalMachineAliasStateKey)
	if err != nil {
		return err
	}
	if recorded != "" && recorded != alias {
		return fmt.Errorf("local_machine_alias differs from the archive; migrate session IDs before changing or removing it")
	}
	if alias == "" {
		return nil
	}
	var count int
	err = db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM sessions WHERE instr(id, '~') = 0 AND
 (machine = '' OR machine = 'local' OR machine IN (SELECT value FROM pg_sync_state WHERE key IN ('artifact_local_installation_id','artifact_local_machine_name')))`).Scan(&count)
	if err != nil {
		return err
	}
	if count != 0 {
		return fmt.Errorf("%d local sessions need explicit ID migration before enabling local_machine_alias", count)
	}
	var conflicts int
	err = db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM sessions WHERE substr(id,1,?) = ? AND
 machine NOT IN ('','local',COALESCE((SELECT value FROM pg_sync_state WHERE key='artifact_local_installation_id'),''),COALESCE((SELECT value FROM pg_sync_state WHERE key='artifact_local_machine_name'),''))`, len(alias)+1, alias+"~").Scan(&conflicts)
	if err != nil {
		return err
	}
	if conflicts != 0 {
		return fmt.Errorf("local_machine_alias conflicts with %d foreign sessions", conflicts)
	}
	origin, err := db.GetSyncState(ctx, "artifact_origin_id")
	if err != nil {
		return err
	}
	if origin != "" && origin != alias {
		return fmt.Errorf("artifact origin differs from local_machine_alias; explicit artifact migration is required")
	}
	if recorded == alias {
		return nil
	}
	return db.SetSyncState(ctx, LocalMachineAliasStateKey, alias)
}

func (db *DB) LocalMachineAlias(ctx context.Context) (string, error) {
	return db.GetSyncState(ctx, LocalMachineAliasStateKey)
}

// IsLocalSession retains source ownership independently of the ID spelling.
func (db *DB) IsLocalSession(ctx context.Context, session Session) bool {
	alias, err := db.LocalMachineAlias(ctx)
	if err != nil {
		return false
	}
	host, _, qualified := strings.Cut(session.ID, "~")
	if qualified && (alias == "" || host != alias) {
		return false
	}
	if !qualified {
		return alias == ""
	}
	owner, err := db.GetSyncState(ctx, "artifact_local_installation_id")
	if err != nil {
		return false
	}
	return session.Machine == "" || session.Machine == "local" || owner != "" && session.Machine == owner
}
