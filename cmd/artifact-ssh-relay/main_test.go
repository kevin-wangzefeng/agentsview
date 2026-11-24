package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gofrs/flock"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/artifact"
	"go.kenn.io/agentsview/internal/db"
)

func fixture(t *testing.T, alias string) (string, *db.DB) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.toml"), []byte("local_machine_alias = \""+alias+"\"\n"), 0600))
	d, e := db.OpenIsolated(t.Context(), filepath.Join(dir, "sessions.db"))
	require.NoError(t, e)
	require.NoError(t, d.ConfigureLocalMachineAlias(t.Context(), alias))
	return dir, d
}
func seed(t *testing.T, d *db.DB, id, content string) {
	require.NoError(t, d.UpsertSession(t.Context(), db.Session{ID: id, Machine: "local", Agent: "codex", Project: "project", MessageCount: 1, UserMessageCount: 1}))
	require.NoError(t, d.ReplaceSessionMessages(t.Context(), id, []db.Message{{SessionID: id, Ordinal: 3, Role: "user", Content: content, ContentLength: len(content)}}))
}
func export(t *testing.T, dir string, d *db.DB, alias string) {
	r, e := artifact.OpenRepository(t.Context(), dir)
	require.NoError(t, e)
	_, e = artifact.EnsureOrigin(t.Context(), d)
	require.NoError(t, e)
	_, e = artifact.ExportToStore(t.Context(), d, r.Content(), artifact.ExportOptions{Origin: alias})
	require.NoError(t, e)
	require.NoError(t, r.Close())
}
func TestOneWayRelayReplayAndIncremental(t *testing.T) {
	const localID, peerID = "server-b~codex:shared", "laptop-a~codex:shared"
	a, da := fixture(t, "laptop-a")
	defer da.Close()
	b, dbb := fixture(t, "server-b")
	seed(t, dbb, localID, "keep native")
	local, err := dbb.GetMessages(t.Context(), localID, 0, 10, true)
	require.NoError(t, err)
	require.Len(t, local, 1)
	require.NoError(t, dbb.Close())
	target := filepath.Join(t.TempDir(), "target")
	publishState := filepath.Join(a, "relay.json")
	receiveState := filepath.Join(b, "state", "relay.json")
	journal := filepath.Join(target, ".agentsview-journal/head.json")
	readMessage := func(d *db.DB, id string) db.Message {
		t.Helper()
		m, err := d.GetMessages(t.Context(), id, 0, 10, true)
		require.NoError(t, err)
		require.Len(t, m, 1)
		require.Equal(t, 3, m[0].Ordinal)
		return m[0]
	}
	readReceiver := func(check func(*db.DB)) {
		t.Helper()
		d, err := db.OpenReadOnly(t.Context(), filepath.Join(b, "sessions.db"))
		require.NoError(t, err)
		defer func() { require.NoError(t, d.Close()) }()
		check(d)
	}
	for iteration, want := range []string{"first", "second"} {
		seed(t, da, peerID, want)
		export(t, a, da, "laptop-a")
		require.NoError(t, relay(t.Context(), "publish", a, target, publishState, ""))
		head, err := os.ReadFile(journal)
		require.NoError(t, err)
		if iteration == 0 {
			// Loading absent state is allowed, but writing it after the pull fails.
			err = relay(t.Context(), "receive", b, target, receiveState, "laptop-a")
			var stateErr *os.PathError
			require.ErrorAs(t, err, &stateErr)
			require.ErrorIs(t, stateErr, os.ErrNotExist)
			require.Equal(t, receiveState+".tmp", stateErr.Path)
			readReceiver(func(d *db.DB) {
				pending, _, err := d.ArtifactImportQueueStats(t.Context())
				require.NoError(t, err)
				require.Positive(t, pending, "the pull must queue a checkpoint before saving state")
				notYetImported, err := d.GetSessionFull(t.Context(), peerID)
				require.NoError(t, err)
				require.Nil(t, notYetImported)
			})
			require.NoError(t, os.Mkdir(filepath.Dir(receiveState), 0o700))
		}
		var importedMessageID int64
		for repeat := 0; repeat < 2; repeat++ {
			require.NoError(t, relay(t.Context(), "receive", b, target, receiveState, "laptop-a"))
			require.FileExists(t, receiveState)
			after, err := os.ReadFile(journal)
			require.NoError(t, err)
			require.Equal(t, head, after, "receiver must not append to journal")
			readReceiver(func(d *db.DB) {
				s, err := d.GetSessionFull(t.Context(), peerID)
				require.NoError(t, err)
				require.NotNil(t, s)
				require.Equal(t, "laptop-a", s.Machine)
				got := readMessage(d, peerID)
				require.Equal(t, want, got.Content)
				if repeat == 0 {
					importedMessageID = got.ID
				} else {
					require.Equal(t, importedMessageID, got.ID, "replay must retain the imported message row")
				}
				require.Equal(t, local[0], readMessage(d, localID))
				pending, _, err := d.ArtifactImportQueueStats(t.Context())
				require.NoError(t, err)
				require.Zero(t, pending)
				var count int
				require.NoError(t, d.Reader().QueryRow(t.Context(), "SELECT count(*) FROM sessions").Scan(&count))
				require.Equal(t, 2, count, "only the qualified local and peer rows should exist")
			})
		}
	}
}
func TestReceiverRefusesActiveWriter(t *testing.T) {
	dir, d := fixture(t, "server-b")
	require.NoError(t, d.Close())
	lock := flock.New(filepath.Join(dir, "db.write.lock"))
	ok, e := lock.TryLock()
	require.NoError(t, e)
	require.True(t, ok)
	defer lock.Unlock()
	e = relay(t.Context(), "receive", dir, t.TempDir(), filepath.Join(dir, "relay.json"), "laptop-a")
	require.ErrorContains(t, e, "writer is running")
}
func TestReceiverRejectsUnexpectedOrigin(t *testing.T) {
	a, d := fixture(t, "laptop-a")
	defer d.Close()
	seed(t, d, "laptop-a~codex:one", "hello")
	export(t, a, d, "laptop-a")
	target := filepath.Join(t.TempDir(), "target")
	require.NoError(t, relay(t.Context(), "publish", a, target, filepath.Join(a, "relay.json"), ""))
	b, other := fixture(t, "server-b")
	require.NoError(t, other.Close())
	e := relay(t.Context(), "receive", b, target, filepath.Join(b, "relay.json"), "different-c")
	require.ErrorContains(t, e, "unexpected peer origin")
}
