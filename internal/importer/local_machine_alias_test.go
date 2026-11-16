package importer

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/db"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNamespacedChatGPTImportIsIdempotent(t *testing.T) {
	d := testDB(t)
	ctx := t.Context()
	require.NoError(t, d.ConfigureLocalMachineAlias(ctx, "laptop-a"))
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "conversations.json"), []byte(testChatGPTConv), 0600))
	first, err := ImportChatGPT(ctx, d, dir, "", nil)
	require.NoError(t, err)
	assert.Equal(t, 1, first.Imported)
	second, err := ImportChatGPT(ctx, d, dir, "", nil)
	require.NoError(t, err)
	assert.Equal(t, 1, second.Skipped)
	s, err := d.GetSession(ctx, "laptop-a~chatgpt:cg-1")
	require.NoError(t, err)
	require.NotNil(t, s)
	old, err := d.GetSession(ctx, "chatgpt:cg-1")
	require.NoError(t, err)
	assert.Nil(t, old)
	messages, err := d.GetAllMessages(ctx, s.ID)
	require.NoError(t, err)
	require.NotEmpty(t, messages)
	for _, m := range messages {
		assert.Equal(t, s.ID, m.SessionID)
	}
}
func TestNamespacedGeminiAppsImport(t *testing.T) {
	d := testDB(t)
	ctx := t.Context()
	require.NoError(t, d.ConfigureLocalMachineAlias(ctx, "laptop-a"))
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "activity.html"), []byte(sanitizedGeminiAppsImportHTML), 0600))
	stats, err := ImportGeminiApps(ctx, d, dir, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, stats.Imported)
	sessions, err := d.ListSessions(ctx, db.SessionFilter{Agent: "gemini-apps"})
	require.NoError(t, err)
	for _, s := range sessions.Sessions {
		assert.Contains(t, s.ID, "laptop-a~gemini-apps:")
	}
}

func TestNamespacedClaudeAIImport(t *testing.T) {
	d := testDB(t)
	ctx := t.Context()
	require.NoError(t, d.ConfigureLocalMachineAlias(ctx, "laptop-a"))
	first, err := ImportClaudeAI(ctx, d, strings.NewReader(testConversationsJSON), nil)
	require.NoError(t, err)
	require.Equal(t, 1, first.Imported)
	again, err := ImportClaudeAI(ctx, d, strings.NewReader(testConversationsJSON), nil)
	require.NoError(t, err)
	require.Zero(t, again.Imported)
	require.GreaterOrEqual(t, again.Skipped, 1)
	s, err := d.GetSession(ctx, "laptop-a~claude-ai:import-test-001")
	require.NoError(t, err)
	require.NotNil(t, s)
	old, err := d.GetSession(ctx, "claude-ai:import-test-001")
	require.NoError(t, err)
	require.Nil(t, old)
}
