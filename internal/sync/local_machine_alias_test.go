package sync_test

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/dbtest"
	"go.kenn.io/agentsview/internal/parser"
	syncpkg "go.kenn.io/agentsview/internal/sync"
	"path/filepath"
	"testing"
)

func TestNamespacedHermesLocalAndRemoteIdentity(t *testing.T) {
	root := t.TempDir()
	writeHermesSyncStateDB(t, root)
	local := dbtest.OpenTestDB(t)
	require.NoError(t, local.ConfigureLocalMachineAlias(t.Context(), "server-a"))
	cfg := syncpkg.EngineConfig{AgentDirs: map[parser.AgentType][]string{parser.AgentHermes: {filepath.Join(root, "sessions")}}, Machine: "local", IDPrefix: "server-a~"}
	engine := syncpkg.NewEngine(t.Context(), local, cfg)
	defer engine.Close()
	assert.Equal(t, 1, engine.SyncAll(t.Context(), nil).Synced)
	first, err := local.GetSession(t.Context(), "server-a~hermes:child")
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.NotEmpty(t, engine.FindSourceFile(t.Context(), first.ID))
	assert.NotZero(t, engine.SourceMtime(t.Context(), first.ID))
	require.NoError(t, engine.SyncSingleSessionContext(t.Context(), first.ID))
	peer := dbtest.OpenTestDB(t)
	cfg.Machine = "server-a"
	cfg.Ephemeral = true
	remote := syncpkg.NewEngine(t.Context(), peer, cfg)
	defer remote.Close()
	assert.Equal(t, 1, remote.SyncAll(t.Context(), nil).Synced)
	copied, err := peer.GetSession(t.Context(), first.ID)
	require.NoError(t, err)
	require.NotNil(t, copied)
	assert.Equal(t, first.ID, copied.ID)
	assert.Empty(t, remote.FindSourceFile(t.Context(), copied.ID))
	engine.SyncAll(t.Context(), nil)
	missing, err := local.GetSession(t.Context(), "hermes:child")
	require.NoError(t, err)
	assert.Nil(t, missing)
	require.NoError(t, local.UpsertSession(t.Context(), db.Session{ID: "server-a~chatgpt:retained", Agent: "chatgpt", Machine: "local"}))
	rebuilt := engine.ResyncAll(t.Context(), nil)
	require.False(t, rebuilt.Aborted, rebuilt.Warnings)
	alias, err := local.LocalMachineAlias(t.Context())
	require.NoError(t, err)
	require.Equal(t, "server-a", alias)
	owned, err := local.GetSession(t.Context(), first.ID)
	require.NoError(t, err)
	require.NotNil(t, owned)
	require.True(t, local.IsLocalSession(t.Context(), *owned))
	retained, err := local.GetSession(t.Context(), "server-a~chatgpt:retained")
	require.NoError(t, err)
	require.NotNil(t, retained)

}
