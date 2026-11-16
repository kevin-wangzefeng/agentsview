package db

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestLocalMachineAliasBinding(t *testing.T) {
	d := testDB(t)
	ctx := t.Context()
	require.NoError(t, d.ConfigureLocalMachineAlias(ctx, "laptop-a"))
	require.NoError(t, d.ConfigureLocalMachineAlias(ctx, "laptop-a"))
	assert.Error(t, d.ConfigureLocalMachineAlias(ctx, "server-a"))
	assert.Error(t, d.ConfigureLocalMachineAlias(ctx, ""))
	assert.True(t, d.IsLocalSession(ctx, Session{ID: "laptop-a~codex:x", Machine: "local"}))
	assert.False(t, d.IsLocalSession(ctx, Session{ID: "server-a~codex:x", Machine: "server-a"}))
	assert.False(t, d.IsLocalSession(ctx, Session{ID: "laptop-a~codex:x", Machine: "server-a"}))
}
func TestLocalMachineAliasRequiresMigration(t *testing.T) {
	d := testDB(t)
	ctx := t.Context()
	require.NoError(t, d.UpsertSession(ctx, Session{ID: "codex:x", Agent: "codex", Machine: "local"}))
	assert.ErrorContains(t, d.ConfigureLocalMachineAlias(ctx, "laptop-a"), "explicit ID migration")
	alias, err := d.LocalMachineAlias(ctx)
	require.NoError(t, err)
	assert.Empty(t, alias)
}
