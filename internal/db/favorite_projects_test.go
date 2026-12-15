package db

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFavoriteProjectsCRUDAndSorting(t *testing.T) {
	d := testDB(t)
	ctx := t.Context()

	// Fresh DB without favorite_projects table should return empty slice cleanly.
	got, err := d.ListFavoriteProjects(ctx, true, true, "recent")
	require.NoError(t, err)
	assert.Empty(t, got)

	// Insert sessions across three projects with distinct counts and activity timestamps.
	endedOld := "2026-10-01T10:00:00Z"
	endedMid := "2026-11-01T10:00:00Z"
	endedNew := "2026-12-01T10:00:00Z"

	for _, s := range []Session{
		{ID: "s1", Project: "alpha/core", Machine: "local", Agent: "claude", MessageCount: 4, UserMessageCount: 2, EndedAt: &endedOld},
		{ID: "s2", Project: "alpha/core", Machine: "local", Agent: "claude", MessageCount: 4, UserMessageCount: 2, EndedAt: &endedMid},
		{ID: "s3", Project: "alpha/core", Machine: "local", Agent: "claude", MessageCount: 4, UserMessageCount: 2, EndedAt: &endedMid},
		{ID: "s4", Project: "beta-app", Machine: "local", Agent: "codex", MessageCount: 4, UserMessageCount: 2, EndedAt: &endedNew},
	} {
		require.NoError(t, d.UpsertSession(ctx, s))
	}

	require.NoError(t, d.AddFavoriteProject(ctx, "alpha/core"))
	require.NoError(t, d.AddFavoriteProject(ctx, "alpha/core")) // idempotent
	require.NoError(t, d.AddFavoriteProject(ctx, "beta-app"))
	require.NoError(t, d.AddFavoriteProject(ctx, "ghost-project"))

	// Default / recent sort: beta-app (Dec) -> alpha/core (Nov) -> ghost-project (stale)
	byRecent, err := d.ListFavoriteProjects(ctx, true, true, "recent")
	require.NoError(t, err)
	require.Len(t, byRecent, 3)
	assert.Equal(t, "beta-app", byRecent[0].Name)
	assert.Equal(t, 1, byRecent[0].SessionCount)
	assert.False(t, byRecent[0].Stale)
	assert.Equal(t, "alpha/core", byRecent[1].Name)
	assert.Equal(t, 3, byRecent[1].SessionCount)
	assert.Equal(t, "ghost-project", byRecent[2].Name)
	assert.Equal(t, 0, byRecent[2].SessionCount)
	assert.True(t, byRecent[2].Stale)

	// Sessions sort: alpha/core (3) -> beta-app (1) -> ghost-project (0)
	bySessions, err := d.ListFavoriteProjects(ctx, true, true, "sessions")
	require.NoError(t, err)
	require.Len(t, bySessions, 3)
	assert.Equal(t, "alpha/core", bySessions[0].Name)
	assert.Equal(t, "beta-app", bySessions[1].Name)
	assert.Equal(t, "ghost-project", bySessions[2].Name)

	// Remove and bulk update
	require.NoError(t, d.RemoveFavoriteProject(ctx, "ghost-project"))
	require.NoError(t, d.BulkUpdateFavoriteProjects(ctx, []string{"gamma"}, []string{"beta-app"}))

	afterBulk, err := d.ListFavoriteProjects(ctx, true, true, "recent")
	require.NoError(t, err)
	require.Len(t, afterBulk, 2)
	assert.Equal(t, "alpha/core", afterBulk[0].Name)
	assert.Equal(t, "gamma", afterBulk[1].Name)
}

func TestFavoriteProjectsExportImportAndReadOnly(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "fav.db")
	ctx := t.Context()
	d, err := Open(ctx, dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = d.Close() })

	require.NoError(t, d.AddFavoriteProject(ctx, "proj-b"))
	require.NoError(t, d.AddFavoriteProject(ctx, "proj-a"))

	snap, err := d.ExportFavoriteProjects(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, snap.Version)
	assert.Equal(t, []string{"proj-a", "proj-b"}, snap.Projects)

	// Merge mode adds new and skips existing
	mergeRes, err := d.ImportFavoriteProjects(ctx, []string{"proj-b", "proj-c", " ", "proj-c"}, "merge")
	require.NoError(t, err)
	assert.Equal(t, FavoriteProjectsImportResult{Added: 1, Removed: 0, Skipped: 1, Total: 3}, mergeRes)

	// Replace mode removes unlisted entries
	replaceRes, err := d.ImportFavoriteProjects(ctx, []string{"proj-c", "proj-d"}, "replace")
	require.NoError(t, err)
	assert.Equal(t, FavoriteProjectsImportResult{Added: 1, Removed: 2, Skipped: 1, Total: 2}, replaceRes)

	// Read-only DB can read but rejects mutations with ErrReadOnly.
	ro, err := OpenReadOnly(ctx, dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ro.Close() })

	list, err := ro.ListFavoriteProjects(ctx, true, true, "recent")
	require.NoError(t, err)
	assert.Len(t, list, 2)

	assert.ErrorIs(t, ro.AddFavoriteProject(ctx, "proj-x"), ErrReadOnly)
	assert.ErrorIs(t, ro.RemoveFavoriteProject(ctx, "proj-c"), ErrReadOnly)
	assert.ErrorIs(t, ro.BulkUpdateFavoriteProjects(ctx, []string{"proj-x"}, nil), ErrReadOnly)
	_, err = ro.ImportFavoriteProjects(ctx, []string{"proj-x"}, "merge")
	assert.ErrorIs(t, err, ErrReadOnly)
}
