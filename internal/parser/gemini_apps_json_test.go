package parser

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sanitizedGeminiJSON = `{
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

func geminiJSONFixture(t *testing.T) geminiJSONDocument {
	t.Helper()
	var d geminiJSONDocument
	require.NoError(t, json.Unmarshal([]byte(sanitizedGeminiJSON), &d))
	return d
}
func TestGeminiJSONIdentityAndMessages(t *testing.T) {
	d := geminiJSONFixture(t)
	r, err := parseGeminiJSONDocument(d)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(r.Session.ID, "gemini-apps:json:"))
	assert.Equal(t, "A real conversation title", r.Session.SessionName)
	assert.Equal(t, "gemini-exporter-domain/v1", r.Session.SourceVersion)
	assert.Equal(t, "complete", r.Session.ExportQuality)
	require.Len(t, r.Messages, 2)
	assert.Equal(t, "question", r.Session.FirstMessage)
	assert.Equal(t, "answer", r.Messages[1].Content)
	assert.Equal(t, "r_one", r.Messages[0].SourceUUID)
	assert.Equal(t, "rc_one", r.Messages[1].SourceUUID)
	assert.Equal(t, RoleUser, r.Messages[0].Role)
	assert.Equal(t, RoleAssistant, r.Messages[1].Role)
	assert.Equal(t, int64(1735689600123), r.Messages[0].Timestamp.UnixMilli())
	id := r.Session.ID
	d.Account.ProviderAccountID = "different-account"
	other, err := parseGeminiJSONDocument(d)
	require.NoError(t, err)
	assert.NotEqual(t, id, other.Session.ID)
}
func TestGeminiJSONRejectsInvalidSnapshots(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*geminiJSONDocument)
	}{
		{"version", func(d *geminiJSONDocument) { d.Version = 2 }},
		{"keys", func(d *geminiJSONDocument) { d.Conversation.Detail.Key.ConversationID = "different" }},
		{"role", func(d *geminiJSONDocument) { d.Conversation.Detail.Messages[0].Role = "unknown" }},
		{"duplicate message ID", func(d *geminiJSONDocument) { d.Conversation.Detail.Messages[1].ID = "r_one" }},
		{"time", func(d *geminiJSONDocument) { d.Conversation.Detail.Messages[1].Timestamp-- }},
		{"unknown content", func(d *geminiJSONDocument) { d.Conversation.Detail.Messages[0].Content[0].Type = "future-node" }},
		{"unknown attachment", func(d *geminiJSONDocument) { d.Conversation.Detail.Messages[0].AttachmentIDs = []string{"missing"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := geminiJSONFixture(t)
			tc.edit(&d)
			_, err := parseGeminiJSONDocument(d)
			require.Error(t, err)
		})
	}
}
func TestGeminiJSONPreflightsBeforeCallbacks(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.json"), []byte(sanitizedGeminiJSON), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "b.json"), []byte(`{"format":"gemini-exporter-domain","version":99}`), 0o600))
	provider, ok := NewProvider(AgentGeminiApps, ProviderConfig{})
	require.True(t, ok)
	callbacks := 0
	_, err := provider.(GeminiAppsExportParser).ParseGeminiAppsExport(root, func(r ParseResult) error { callbacks++; return nil })
	require.Error(t, err)
	assert.Zero(t, callbacks)
}
func TestGeminiJSONAttachmentsCitationsAndEmptyRows(t *testing.T) {
	d := geminiJSONFixture(t)
	d.Conversation.Detail.Quality.Status = "partial"
	d.Conversation.Detail.Assets = []geminiJSONAsset{{ID: "a1", Name: "image.png", Kind: "image", SourceURI: "https://example.com/image.png"}}
	d.Resources = map[string]string{"a1": "resource_assets/image.png"}
	d.Conversation.Detail.Messages[0].Content = nil
	d.Conversation.Detail.Messages[0].AttachmentIDs = []string{"a1"}
	d.Conversation.Detail.Messages[1].Citations = []geminiJSONCitation{{ID: "c1", Title: "Reference", URL: "https://example.com/source"}}
	r, err := parseGeminiJSONDocument(d)
	require.NoError(t, err)
	require.Len(t, r.Messages, 2)
	assert.Equal(t, "partial", r.Session.ExportQuality)
	assert.Contains(t, r.Messages[0].Content, "resource_assets/image.png")
	assert.Contains(t, r.Messages[1].Content, "https://example.com/source")
	d.Resources["a1"] = "../outside.png"
	_, err = parseGeminiJSONDocument(d)
	require.ErrorContains(t, err, "nonlocal")
	d.Resources = nil
	d.Conversation.Detail.Messages[0].AttachmentIDs = nil
	r, err = parseGeminiJSONDocument(d)
	require.NoError(t, err)
	require.Len(t, r.Messages, 2)
	assert.Empty(t, r.Messages[0].Content)
}
func TestGeminiJSONMarkdownRendering(t *testing.T) {
	for _, tc := range []struct {
		name string
		node geminiJSONNode
		want string
	}{
		{"code", geminiJSONNode{Type: "code", Code: "  x\n```\n    y"}, "````\n  x\n```\n    y\n````"},
		{"math", geminiJSONNode{Type: "math", Source: "a^2+b^2"}, "$$\na^2+b^2\n$$"},
		{"link", geminiJSONNode{Type: "link", Href: "javascript:alert(1)", Children: []geminiJSONNode{{Type: "text", Text: "safe label"}}}, "safe label"},
		{"list", geminiJSONNode{Type: "list", Ordered: true, Start: 3, Items: []geminiJSONNode{{Blocks: []geminiJSONNode{{Type: "paragraph", Children: []geminiJSONNode{{Type: "text", Text: "one"}}}}}}}, "3. one"},
		{"table", geminiJSONNode{Type: "table", HeaderRows: []geminiJSONNode{{Cells: []geminiJSONNode{{Children: []geminiJSONNode{{Type: "text", Text: "A"}}}}}}, Rows: []geminiJSONNode{{Cells: []geminiJSONNode{{Children: []geminiJSONNode{{Type: "text", Text: "a|b"}}}}}}}, "| A |\n| --- | \n| a\\|b |"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, err := renderGeminiJSONNodes([]geminiJSONNode{tc.node})
			require.NoError(t, err)
			assert.Contains(t, text, tc.want)
		})
	}
}
