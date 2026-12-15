package server_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/db"
)

type favProjectsTestResponse struct {
	Projects []db.FavoriteProject `json:"projects"`
}

func TestFavoriteProjectsRoutesEndToEnd(t *testing.T) {
	te := setup(t)

	ended := "2026-12-10T08:00:00Z"
	require.NoError(t, te.db.UpsertSession(t.Context(), db.Session{
		ID:               "sess-fav-1",
		Project:          "org/repo-with-slash",
		Machine:          "local",
		Agent:            "codex",
		MessageCount:     4,
		UserMessageCount: 2,
		EndedAt:          &ended,
	}))

	// 1. Add favorite with slash in project name (works cleanly via JSON body)
	w := te.post(t, "/api/v1/favorite-projects", `{"project_name":"org/repo-with-slash"}`)
	assert.Equal(t, http.StatusNoContent, w.Code)

	// 2. Bulk add stale project
	w = te.post(t, "/api/v1/favorite-projects/bulk", `{"add":["stale-proj"]}`)
	assert.Equal(t, http.StatusNoContent, w.Code)

	// 3. List favorites
	w = te.get(t, "/api/v1/favorite-projects?sort=recent")
	require.Equal(t, http.StatusOK, w.Code)
	var listResp favProjectsTestResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listResp))
	require.Len(t, listResp.Projects, 2)
	assert.Equal(t, "org/repo-with-slash", listResp.Projects[0].Name)
	assert.Equal(t, 1, listResp.Projects[0].SessionCount)
	assert.False(t, listResp.Projects[0].Stale)
	assert.Equal(t, "stale-proj", listResp.Projects[1].Name)
	assert.True(t, listResp.Projects[1].Stale)

	// 4. Export snapshot
	w = te.get(t, "/api/v1/favorite-projects/export")
	require.Equal(t, http.StatusOK, w.Code)
	var snap db.FavoriteProjectsSnapshot
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &snap))
	assert.Equal(t, 1, snap.Version)
	assert.Equal(t, []string{"org/repo-with-slash", "stale-proj"}, snap.Projects)

	// 5. Remove via query param
	w = te.requestJSON(t, http.MethodDelete, "/api/v1/favorite-projects?project_name="+url.QueryEscape("org/repo-with-slash"), "")
	assert.Equal(t, http.StatusNoContent, w.Code)

	// 6. Import with replace mode
	w = te.post(t, "/api/v1/favorite-projects/import", `{"mode":"replace","projects":["imported-1","imported-2"]}`)
	require.Equal(t, http.StatusOK, w.Code)
	var imp db.FavoriteProjectsImportResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &imp))
	assert.Equal(t, 2, imp.Added)
	assert.Equal(t, 1, imp.Removed)
	assert.Equal(t, 2, imp.Total)

	// 7. Verify hidden from OpenAPI contract (keeps generated frontend client untouched)
	w = te.get(t, "/api/v1/openapi.json")
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), "/api/v1/favorite-projects")
}
