package artifact

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/db"
	"testing"
)

func TestNamespacedArtifactWireIdentity(t *testing.T) {
	parent := "laptop-a~codex:parent"
	row := &db.Session{ID: "laptop-a~codex:child", ParentSessionID: &parent}
	native, _, err := nativeArtifactSession("laptop-a", row, nil)
	require.NoError(t, err)
	assert.Equal(t, "codex:child", native.ID)
	assert.Equal(t, "codex:parent", *native.ParentSessionID)
	assert.Equal(t, "laptop-a~codex:child", row.ID)
	assert.Equal(t, "laptop-a~codex:child", artifactGlobalSessionID("laptop-a", row.ID))
	_, _, err = nativeArtifactSession("server-a", row, nil)
	assert.Error(t, err)
}

func TestNamespacedExportPublicationAndRepeat(t *testing.T) {
	d := testDB(t)
	ctx := t.Context()
	const origin = "laptop-a"
	require.NoError(t, d.ConfigureLocalMachineAlias(ctx, origin))
	got, err := EnsureOrigin(ctx, d)
	require.NoError(t, err)
	require.Equal(t, origin, got)
	for _, id := range []string{"codex:a", "codex:b"} {
		seedSession(t, d, origin+"~"+id, "alpha")
	}
	store := newTestArtifactStore(t)
	result, err := ExportToStore(ctx, d, store, ExportOptions{Origin: origin})
	require.NoError(t, err)
	assert.Equal(t, 2, result.ExportedSessions)
	cp := latestStoreCheckpointForTest(t, store, origin)
	assert.Len(t, cp.Sessions, 2)
	assert.Contains(t, cp.Sessions, origin+"~codex:a")
	first, revision, more, err := d.ArtifactPublicationPage(ctx, origin, "", 1)
	require.NoError(t, err)
	require.Len(t, first, 1)
	assert.Equal(t, "codex:a", first[0].SessionID)
	assert.True(t, more)
	next, rev, more, err := d.ArtifactPublicationPage(ctx, origin, first[0].SessionID, 1)
	require.NoError(t, err)
	assert.Equal(t, revision, rev)
	require.Len(t, next, 1)
	assert.Equal(t, "codex:b", next[0].SessionID)
	assert.False(t, more)
	again, err := ExportToStore(ctx, d, store, ExportOptions{Origin: origin, Full: true})
	require.NoError(t, err)
	assert.False(t, again.CheckpointCreated)
	manifests, err := firstStoreEntryPage(ctx, store, origin, KindManifests, 10)
	require.NoError(t, err)
	for _, entry := range manifests.Items {
		m, err := decodeManifestWithLimits(readContractArtifact(t, store, entry.Ref), productionArtifactLimits())
		require.NoError(t, err)
		assert.NotContains(t, m.NativeSessionID, "~")
	}
}
