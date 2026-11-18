package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func groupedGeminiCell(id, stamp, prompt, answer string) string {
	return `<div class="outer-cell"><div class="header-cell">Gemini Apps</div><div class="content-cell">Prompted&nbsp;` + prompt + `<br>` + stamp + `<br><p>` + answer + `</p></div><div class="content-cell"><b>Details</b><a href="https://gemini.google.com/app/` + id + `">conversation</a></div></div>`
}

func TestGeminiAppsGroupsConversationAcrossFiles(t *testing.T) {
	root := t.TempDir()
	early := groupedGeminiCell("abc123", "Jan 1, 2025, 1:00:00 PM UTC", "first", "answer one")
	late := groupedGeminiCell("abc123", "Jan 2, 2025, 1:00:00 PM UTC", "second", "answer two")
	other := groupedGeminiCell("other", "Jan 3, 2025, 1:00:00 PM UTC", "other", "other answer")
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.html"), []byte(geminiAppsPromptedDocument(late, other)), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "b.html"), []byte(geminiAppsPromptedDocument(early, late)), 0o600))
	p, ok := NewProvider(AgentGeminiApps, ProviderConfig{})
	require.True(t, ok)
	var results []ParseResult
	summary, err := p.(GeminiAppsExportParser).ParseGeminiAppsExport(root, func(r ParseResult) error { results = append(results, r); return nil })
	require.NoError(t, err)
	assert.Zero(t, summary.Errors)
	require.Len(t, results, 2)
	r := results[0]
	assert.True(t, strings.HasPrefix(r.Session.ID, "gemini-apps:conversation:"))
	require.Len(t, r.Messages, 4)
	assert.Equal(t, 2, r.Session.UserMessageCount)
	assert.Equal(t, 4, r.Session.MessageCount)
	assert.Equal(t, "first", r.Session.FirstMessage)
	assert.Equal(t, "first", r.Session.SessionName)
	assert.Equal(t, "2025-01-01T13:00:00Z", r.Session.StartedAt.UTC().Format(time.RFC3339))
	assert.Equal(t, "2025-01-02T13:00:00Z", r.Session.EndedAt.UTC().Format(time.RFC3339))
	for i, m := range r.Messages {
		assert.Equal(t, i, m.Ordinal)
		if i%2 == 0 {
			assert.Equal(t, RoleUser, m.Role)
		} else {
			assert.Equal(t, RoleAssistant, m.Role)
		}
	}
	assert.NotEqual(t, r.Session.ID, results[1].Session.ID)
	// Stable ID and complete output despite filename/input order and duplicates.
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.html"), []byte(geminiAppsPromptedDocument(early, late)), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "b.html"), []byte(geminiAppsPromptedDocument(late, other)), 0o600))
	var repeat []ParseResult
	_, err = p.(GeminiAppsExportParser).ParseGeminiAppsExport(root, func(r ParseResult) error { repeat = append(repeat, r); return nil })
	require.NoError(t, err)
	assert.Equal(t, r, repeat[0])
}

func TestGeminiAppsConversationLinkMustBeMetadata(t *testing.T) {
	for _, link := range []string{"https://gemini.google.com/app/abc123", "https://example.com/app/abc123"} {
		t.Run(link, func(t *testing.T) {
			cell := `<div class="outer-cell"><div class="header-cell">Gemini Apps</div><div class="content-cell">Prompted&nbsp;<a href="` + link + `">link in prompt</a><br>Jan 1, 2025, 1:00:00 PM UTC<br><p>answer</p></div></div>`
			ids := parseGeminiAppsIDs(t, geminiAppsPromptedDocument(cell))
			for _, id := range ids {
				assert.NotContains(t, id, "conversation:")
			}
		})
	}
}

func TestGeminiAppsRejectsConflictingRepliesBeforeCallbacks(t *testing.T) {
	root := t.TempDir()
	fixture := geminiAppsPromptedDocument(groupedGeminiCell("abc123", "Jan 1, 2025, 1:00:00 PM UTC", "prompt", "answer one"), groupedGeminiCell("abc123", "Jan 1, 2025, 1:00:00 PM UTC", "prompt", "answer two"))
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.html"), []byte(fixture), 0o600))
	p, ok := NewProvider(AgentGeminiApps, ProviderConfig{})
	require.True(t, ok)
	callbacks := 0
	_, err := p.(GeminiAppsExportParser).ParseGeminiAppsExport(root, func(r ParseResult) error { callbacks++; return nil })
	require.ErrorContains(t, err, "conflicting")
	assert.Zero(t, callbacks)
}

func TestGeminiAppsNormalizeTurnsRetainsDistinctPromptsAndFillsReplies(t *testing.T) {
	stamp := time.Date(2025, 1, 1, 13, 0, 0, 0, time.UTC)
	msg := func(role RoleType, body string) ParsedMessage {
		return ParsedMessage{Role: role, Content: body, Timestamp: stamp, ContentLength: len(body)}
	}
	r := ParseResult{Messages: []ParsedMessage{
		msg(RoleUser, "b"), msg(RoleAssistant, "reply b"),
		msg(RoleUser, "a"),
		msg(RoleUser, "a"), msg(RoleAssistant, "reply a"),
	}}
	require.NoError(t, NormalizeGeminiAppsConversation(&r))
	require.Len(t, r.Messages, 4)
	assert.Equal(t, 2, r.Session.UserMessageCount)
	assert.Equal(t, "a", r.Messages[0].Content)
	assert.Equal(t, "reply a", r.Messages[1].Content)
	assert.Equal(t, "b", r.Messages[2].Content)
	assert.Equal(t, "reply b", r.Messages[3].Content)
}

func TestGeminiAppsAmbiguousConversationMetadataRetainsActivity(t *testing.T) {
	cell := groupedGeminiCell("abc123", "Jan 1, 2025, 1:00:00 PM UTC", "prompt", "answer")
	cell = strings.Replace(cell, `</a></div></div>`, `</a><a href="https://gemini.google.com/app/other456">other conversation</a></div></div>`, 1)
	ids := parseGeminiAppsIDs(t, geminiAppsPromptedDocument(cell))
	require.Len(t, ids, 1)
	for _, id := range ids {
		assert.NotContains(t, id, "conversation:")
	}
}
