package sync

import (
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/db"
	"testing"
)

func TestLocalNamespacePreservesForeignSources(t *testing.T) {
	d := openTestDB(t)
	require.NoError(t, d.ConfigureLocalMachineAlias(t.Context(), "laptop-a"))
	e := NewEngine(t.Context(), d, EngineConfig{IDPrefix: "laptop-a~", Machine: "local", Ephemeral: true})
	defer e.Close()
	require.True(t, e.localNamespace)
	require.Equal(t, "laptop-a~codex:x", e.prefixedSessionID("codex:x"))
	require.Equal(t, "server-a~codex:x", e.prefixedSessionID("server-a~codex:x"))
	s := db.Session{ID: "server-a~codex:x"}
	msgs := []db.Message{{SessionID: s.ID, ToolCalls: []db.ToolCall{{SubagentSessionID: "server-a~codex:y"}}}}
	require.NoError(t, e.applyRemoteRewritesContext(t.Context(), &s, msgs))
	require.Equal(t, "server-a~codex:x", s.ID)
	require.Equal(t, s.ID, msgs[0].SessionID)
	require.Equal(t, "server-a~codex:y", msgs[0].ToolCalls[0].SubagentSessionID)
}
