package main

import (
	"context"
	"github.com/gofrs/flock"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/artifact"
	"go.kenn.io/agentsview/internal/db"
	"os"
	"path/filepath"
	"testing"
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
	a, da := fixture(t, "laptop-a")
	defer da.Close()
	b, dbb := fixture(t, "server-b")
	seed(t, dbb, "server-b~codex:native", "keep native")
	require.NoError(t, dbb.Close())
	seed(t, da, "laptop-a~codex:one", "first")
	export(t, a, da, "laptop-a")
	target := filepath.Join(t.TempDir(), "target")
	as := filepath.Join(a, "relay.json")
	bs := filepath.Join(b, "relay.json")
	for iteration := 0; iteration < 2; iteration++ {
		require.NoError(t, relay(context.Background(), "publish", a, target, as, ""))
		head, e := os.ReadFile(filepath.Join(target, ".agentsview-journal/head.json"))
		require.NoError(t, e)
		for repeat := 0; repeat < 2; repeat++ {
			require.NoError(t, relay(t.Context(), "receive", b, target, bs, "laptop-a"))
			after, e := os.ReadFile(filepath.Join(target, ".agentsview-journal/head.json"))
			require.NoError(t, e)
			require.Equal(t, string(head), string(after), "receiver must not append to journal")
		}
		d, e := db.OpenReadOnly(t.Context(), filepath.Join(b, "sessions.db"))
		require.NoError(t, e)
		s, e := d.GetSessionFull(t.Context(), "laptop-a~codex:one")
		require.NoError(t, e)
		require.NotNil(t, s)
		require.Equal(t, "laptop-a", s.Machine)
		m, e := d.GetMessages(t.Context(), s.ID, 0, 10, true)
		require.NoError(t, e)
		require.Len(t, m, 1)
		require.Equal(t, 3, m[0].Ordinal)
		want := "first"
		if iteration == 1 {
			want = "second"
		}
		require.Equal(t, want, m[0].Content)
		native, e := d.GetMessages(t.Context(), "server-b~codex:native", 0, 10, true)
		require.NoError(t, e)
		require.Equal(t, "keep native", native[0].Content)
		require.NoError(t, d.Close())
		seed(t, da, "laptop-a~codex:one", "second")
		export(t, a, da, "laptop-a")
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
