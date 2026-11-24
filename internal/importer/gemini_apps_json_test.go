package importer

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/db"
)

const geminiJSONImportFixture = `{
 "format":"gemini-exporter-domain","version":1,
 "account":{"id":"account-export-id","providerAccountId":"provider-account-id"},
 "conversation":{
  "index":{"key":{"accountId":"account-export-id","conversationId":"abc123"},"title":"A real conversation title"},
  "detail":{"key":{"accountId":"account-export-id","conversationId":"abc123"},"quality":{"status":"complete"},"assets":[],
   "messages":[
    {"id":"r_one","role":"user","timestamp":1735689600123,"content":[{"type":"paragraph","children":[{"type":"text","text":"question"}]}]},
    {"id":"rc_one","role":"assistant","timestamp":1735689600123,"content":[{"type":"paragraph","children":[{"type":"text","text":"answer"}]}]}
   ]}
 }
}`

func TestImportGeminiJSONPreservesIDsAndRejectsRewrites(t *testing.T) {
	d := testDB(t)
	path := filepath.Join(t.TempDir(), "conversation.json")
	require.NoError(t, os.WriteFile(path, []byte(geminiJSONImportFixture), 0o600))
	first, err := ImportGeminiApps(t.Context(), d, path, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, first.Imported)
	assert.Zero(t, first.Errors)
	page, err := d.ListSessions(t.Context(), db.SessionFilter{Agent: "gemini-apps"})
	require.NoError(t, err)
	require.Len(t, page.Sessions, 1)
	s := page.Sessions[0]
	assert.Equal(t, "A real conversation title", *s.DisplayName)
	msgs, err := d.GetAllMessages(t.Context(), s.ID)
	require.NoError(t, err)
	require.Len(t, msgs, 2)
	assert.Equal(t, "r_one", msgs[0].SourceUUID)
	assert.Equal(t, "rc_one", msgs[1].SourceUUID)
	second, err := ImportGeminiApps(t.Context(), d, path, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, second.Skipped)
	assert.Zero(t, second.Errors)
	changed := strings.Replace(geminiJSONImportFixture, `"text":"answer"`, `"text":"changed"`, 1)
	require.NoError(t, os.WriteFile(path, []byte(changed), 0o600))
	stats, err := ImportGeminiApps(t.Context(), d, path, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, stats.Errors)
	require.Len(t, stats.Refusals, 1)
	assert.Equal(t, RefusalDiverged, stats.Refusals[0].Reason)
	after, err := d.GetAllMessages(t.Context(), s.ID)
	require.NoError(t, err)
	assert.Equal(t, msgs, after)
}

func TestNamespacedGeminiJSONKeepsProviderAccountsSeparate(t *testing.T) {
	d := testDB(t)
	ctx := t.Context()
	const installation, alias = "installation-a", "laptop-a"
	_, err := d.EnsureInstallationIdentity(ctx, installation)
	require.NoError(t, err)
	require.NoError(t, d.ConfigureLocalMachineAlias(ctx, alias))
	path := filepath.Join(t.TempDir(), "conversation.json")
	importJSON := func(body string) ImportStats {
		t.Helper()
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
		stats, err := ImportGeminiApps(ctx, d, path, nil, installation)
		require.NoError(t, err)
		return stats
	}
	assert.Equal(t, ImportStats{Imported: 1}, importJSON(geminiJSONImportFixture))
	initial, err := d.ListSessions(ctx, db.SessionFilter{Agent: "gemini-apps"})
	require.NoError(t, err)
	require.Len(t, initial.Sessions, 1)
	firstID := initial.Sessions[0].ID
	assert.Equal(t, ImportStats{Skipped: 1}, importJSON(geminiJSONImportFixture))
	partial := strings.Replace(geminiJSONImportFixture, `"status":"complete"`, `"status":"partial"`, 1)
	assert.Equal(t, ImportStats{Skipped: 1}, importJSON(partial))
	other := strings.Replace(geminiJSONImportFixture, `"provider-account-id"`, `"different-provider-account"`, 1)
	assert.Equal(t, ImportStats{Imported: 1}, importJSON(other))
	page, err := d.ListSessions(ctx, db.SessionFilter{Agent: "gemini-apps"})
	require.NoError(t, err)
	require.Len(t, page.Sessions, 2)
	for _, row := range page.Sessions {
		assert.True(t, strings.HasPrefix(row.ID, alias+"~gemini-apps:json:"))
		session, err := d.GetSessionFull(ctx, row.ID)
		require.NoError(t, err)
		require.NotNil(t, session)
		assert.Equal(t, installation, session.Machine)
		quality := "export-quality=complete"
		if row.ID == firstID {
			quality = "export-quality=partial"
		}
		assert.ElementsMatch(t, []string{"source=gemini-json", quality}, session.Labels)
		messages, err := d.GetAllMessages(ctx, row.ID)
		require.NoError(t, err)
		require.Len(t, messages, 2)
		assert.Equal(t, "r_one", messages[0].SourceUUID)
		assert.Equal(t, "rc_one", messages[1].SourceUUID)
	}
}

func TestImportGeminiJSONAppendsWithoutDroppingHistory(t *testing.T) {
	d := testDB(t)
	path := filepath.Join(t.TempDir(), "conversation.json")
	require.NoError(t, os.WriteFile(path, []byte(geminiJSONImportFixture), 0o600))
	_, err := ImportGeminiApps(t.Context(), d, path, nil)
	require.NoError(t, err)
	var document map[string]any
	require.NoError(t, json.Unmarshal([]byte(geminiJSONImportFixture), &document))
	detail := document["conversation"].(map[string]any)["detail"].(map[string]any)
	messages := detail["messages"].([]any)
	// Decode numbers as float64 in a generic tree; preserve exact milliseconds.
	detail["messages"] = append(messages, map[string]any{"id": "r_two", "role": "user", "timestamp": int64(1735689601123), "content": []any{map[string]any{"type": "paragraph", "children": []any{map[string]any{"type": "text", "text": "follow up"}}}}})
	raw, err := json.Marshal(document)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	stats, err := ImportGeminiApps(t.Context(), d, path, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, stats.Updated)
	assert.Zero(t, stats.Errors)
	page, err := d.ListSessions(t.Context(), db.SessionFilter{Agent: "gemini-apps"})
	require.NoError(t, err)
	require.Len(t, page.Sessions, 1)
	assert.Equal(t, 3, page.Sessions[0].MessageCount)
	require.NoError(t, os.WriteFile(path, []byte(geminiJSONImportFixture), 0o600))
	shorter, err := ImportGeminiApps(t.Context(), d, path, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, shorter.Errors)
	require.Len(t, shorter.Refusals, 1)
	assert.Equal(t, RefusalShorterExport, shorter.Refusals[0].Reason)
}
