package importer

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
)

const browserAlias, browserInstallation = "laptop-a", "installation-a"

func namespacedBrowserArchive(t *testing.T, agent parser.AgentType, nativeID string) (*db.DB, string, string) {
	t.Helper()
	d := testDB(t)
	ctx := t.Context()
	_, err := d.EnsureInstallationIdentity(ctx, browserInstallation)
	require.NoError(t, err)
	require.NoError(t, d.ConfigureLocalMachineAlias(ctx, browserAlias))
	localID, peerID := browserAlias+"~"+nativeID, "peer-b~"+nativeID
	require.NoError(t, d.UpsertSession(ctx, db.Session{ID: peerID, Machine: "peer-b", Agent: string(agent), Project: "peer-project"}))
	return d, localID, peerID
}

func assertBrowserFreshnessKey(t *testing.T, d *db.DB, agent parser.AgentType, nativeID, localID, peerID string) {
	t.Helper()
	ctx := t.Context()
	_, ok, err := d.GetProviderStatHash(ctx, agent, localID)
	require.NoError(t, err)
	assert.True(t, ok, "freshness belongs to the qualified local row")
	for _, id := range []string{nativeID, peerID} {
		_, ok, err := d.GetProviderStatHash(ctx, agent, id)
		require.NoError(t, err)
		assert.False(t, ok, "unexpected freshness for %s", id)
	}
	bare, err := d.GetSessionFull(ctx, nativeID)
	require.NoError(t, err)
	assert.Nil(t, bare)
}

func TestNamespacedChatGPTBrowserSyncSharesFileImport(t *testing.T) {
	const (
		nativeID       = "chatgpt:" + chatGPTSyncID
		exportUpdated  = 1706745710
		browserUpdated = exportUpdated + 1
	)
	d, localID, peerID := namespacedBrowserArchive(t, parser.AgentChatGPT, nativeID)
	ctx := t.Context()
	messages := func(id string) []db.Message {
		t.Helper()
		rows, err := d.GetAllMessages(ctx, id)
		require.NoError(t, err)
		return rows
	}
	exported := chatGPTSyncDetail(exportUpdated, false, "Question")
	detail := chatGPTSyncDetail(browserUpdated, false, "Question")
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "conversations.json"), []byte("["+exported+"]"), 0o600))
	stats, err := ImportChatGPT(ctx, d, dir, "", nil, browserInstallation)
	require.NoError(t, err)
	require.Equal(t, ImportStats{Imported: 1}, stats)
	before := messages(localID)
	require.Len(t, before, 2)
	// Keep a higher message ID on the peer so replacement cannot reuse local IDs.
	require.NoError(t, d.ReplaceSessionMessages(ctx, peerID, []db.Message{
		{SessionID: peerID, Role: "user", Content: "Different source", ContentLength: len("Different source")},
	}))
	peer := messages(peerID)
	require.Len(t, peer, 1)
	detailCalls := 0
	run := func(updated int, body string) ImportStats {
		t.Helper()
		stats, err := syncChatGPT(ctx, d, chatGPTSyncFetch(t, strconv.Itoa(updated), body, &detailCalls), BrowserSyncOptions{Machine: browserInstallation}, nil)
		require.NoError(t, err)
		return stats
	}
	// The browser's more recent source timestamp updates the existing session,
	// without replacing its imported message rows or making another session.
	assert.Equal(t, ImportStats{Updated: 1}, run(browserUpdated, detail))
	assert.Equal(t, before, messages(localID))
	updated, err := d.GetSessionFull(ctx, localID)
	require.NoError(t, err)
	require.NotNil(t, updated)
	require.NotNil(t, updated.EndedAt)
	assert.Equal(t, time.Unix(browserUpdated, 0).UTC().Format(time.RFC3339), *updated.EndedAt)
	var count int
	require.NoError(t, d.Reader().QueryRowContext(ctx, "SELECT count(*) FROM sessions").Scan(&count))
	assert.Equal(t, 2, count)
	assertBrowserFreshnessKey(t, d, parser.AgentChatGPT, nativeID, localID, peerID)
	assert.Equal(t, ImportStats{Skipped: 1}, run(browserUpdated, detail))
	assert.Equal(t, 1, detailCalls, "matching freshness avoids fetching the conversation again")

	assert.Equal(t, ImportStats{Updated: 1}, run(browserUpdated+1, chatGPTSyncDetail(browserUpdated+1, true, "Question")))
	after := messages(localID)
	require.Len(t, after, 4)
	assert.Equal(t, before[0].ID, after[0].ID)
	assert.Equal(t, before[1].ID, after[1].ID)
	assert.Empty(t, replacedCopies(t, d, localID))
	assert.Equal(t, ImportStats{Updated: 1}, run(browserUpdated+2, chatGPTSyncDetail(browserUpdated+2, true, "Rewritten question")))
	copies := replacedCopies(t, d, localID)
	require.Len(t, copies, 1)
	assert.Equal(t, []string{"Question", "Answer", "Follow up", "Second answer"}, messageContents(messages(copies[0].ID)))
	assert.Equal(t, []string{"Rewritten question", "Answer", "Follow up", "Second answer"}, messageContents(messages(localID)))

	const otherID = "33333333-3333-4333-8333-333333333333"
	wrong := strings.ReplaceAll(chatGPTSyncDetail(browserUpdated+3, false, "Wrong conversation"), chatGPTSyncID, otherID)
	refused := run(browserUpdated+3, wrong)
	assert.Equal(t, 1, refused.Errors)
	require.Len(t, refused.Refusals, 1)
	assert.Equal(t, localID, refused.Refusals[0].SessionID)
	assert.Len(t, replacedCopies(t, d, localID), 1)
	assert.Equal(t, peer, messages(peerID))
	require.NoError(t, d.SoftDeleteSession(ctx, localID))
	assert.Equal(t, ImportStats{Skipped: 1}, run(browserUpdated+4, detail))
	_, err = d.DeleteSessionIfTrashed(ctx, localID)
	require.NoError(t, err)
	require.True(t, d.IsSessionExcluded(ctx, localID))
	assert.Equal(t, ImportStats{Skipped: 1}, run(browserUpdated+5, detail))
	assert.Equal(t, 4, detailCalls, "trash and exclusion stop the detail fetch even across list updates")
	assert.Equal(t, peer, messages(peerID))
}

func TestNamespacedBrowserSyncArchiveKeys(t *testing.T) {
	for _, tc := range []struct {
		agent    parser.AgentType
		nativeID string
		fixture  func(*testing.T, *int) BrowserFetch
	}{
		{
			agent: parser.AgentClaudeAI, nativeID: "claude-ai:22222222-2222-4222-8222-222222222222",
			fixture: func(t *testing.T, calls *int) BrowserFetch {
				return syncOneFetch(t, syncSummary, func() (BrowserResponse, error) {
					*calls++
					return BrowserResponse{Status: 200, Body: []byte(syncDetail)}, nil
				})
			},
		},
		{
			agent: parser.AgentGeminiApps, nativeID: "gemini-apps:" + geminiTestChat,
			fixture: func(t *testing.T, calls *int) BrowserFetch {
				const time = 1790000000
				fake := &geminiFake{t: t, listAt: time, turns: []any{geminiSyncTurn("one", "Question", "Answer", time)}}
				return func(ctx context.Context, path string) (BrowserResponse, error) {
					v, err := fake.fetch(ctx, path)
					*calls = fake.details
					return v, err
				}
			},
		},
		{
			agent: parser.AgentGrokWeb, nativeID: "grok-web:" + grokTestChat,
			fixture: func(t *testing.T, calls *int) BrowserFetch {
				const at = "2026-10-21T08:00:05Z"
				fake := &grokFake{t: t, modified: at, responses: []map[string]any{
					grokSyncResponse("r1", "", "human", "Question", "2026-10-21T08:00:00Z"),
					grokSyncResponse("r2", "r1", "assistant", "Answer", at),
				}}
				return func(ctx context.Context, path string) (BrowserResponse, error) {
					v, err := fake.fetch(ctx, path)
					*calls = fake.details
					return v, err
				}
			},
		},
	} {
		t.Run(string(tc.agent), func(t *testing.T) {
			d, localID, peerID := namespacedBrowserArchive(t, tc.agent, tc.nativeID)
			ctx := t.Context()
			platform, ok := LookupBrowserPlatform(string(tc.agent))
			require.True(t, ok)
			detailCalls := 0
			fetch := tc.fixture(t, &detailCalls)
			run := func() ImportStats {
				t.Helper()
				stats, err := platform.Sync(ctx, d, fetch, BrowserSyncOptions{Machine: browserInstallation}, nil)
				require.NoError(t, err)
				return stats
			}
			assert.Equal(t, ImportStats{Imported: 1}, run())
			local, err := d.GetSessionFull(ctx, localID)
			require.NoError(t, err)
			require.NotNil(t, local)
			assert.Equal(t, browserInstallation, local.Machine)
			assert.True(t, d.IsLocalSession(ctx, *local))
			assertBrowserFreshnessKey(t, d, tc.agent, tc.nativeID, localID, peerID)
			assert.Equal(t, ImportStats{Skipped: 1}, run())
			wantDetailCalls := 1
			if tc.agent == parser.AgentClaudeAI {
				// An older Claude.ai file export sets the title back. Sync must
				// compare the before and after titles on the qualified row.
				exported := strings.Replace(syncDetail, `"name":"Chat"`, `"name":"Old title"`, 1)
				_, err := ImportClaudeAI(ctx, d, strings.NewReader("["+exported+"]"), nil, browserInstallation)
				require.NoError(t, err)
				assert.Equal(t, ImportStats{Updated: 1}, run())
				local, err := d.GetSessionFull(ctx, localID)
				require.NoError(t, err)
				require.NotNil(t, local)
				require.NotNil(t, local.SessionName)
				assert.Equal(t, "Chat", *local.SessionName)
				assert.Equal(t, ImportStats{Skipped: 1}, run())
				wantDetailCalls++
			}
			require.NoError(t, d.DeleteProviderStatHash(ctx, tc.agent, localID))
			require.NoError(t, d.SoftDeleteSession(ctx, localID))
			assert.Equal(t, ImportStats{Skipped: 1}, run())
			_, err = d.DeleteSessionIfTrashed(ctx, localID)
			require.NoError(t, err)
			require.True(t, d.IsSessionExcluded(ctx, localID))
			assert.Equal(t, ImportStats{Skipped: 1}, run())
			assert.Equal(t, wantDetailCalls, detailCalls)
			peer, err := d.GetSessionFull(ctx, peerID)
			require.NoError(t, err)
			require.NotNil(t, peer)
			assert.Equal(t, "peer-b", peer.Machine)
			assert.False(t, d.IsLocalSession(ctx, *peer))
		})
	}
}
