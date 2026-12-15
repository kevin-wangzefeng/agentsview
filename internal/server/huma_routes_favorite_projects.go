package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"go.kenn.io/agentsview/internal/db"
)

// favoriteProjectStore is a local optional capability interface implemented by
// *db.DB so adding favorite-project persistence never touches db.Store or
// Postgres/ClickHouse/Readbase backends.
type favoriteProjectStore interface {
	ListFavoriteProjects(
		ctx context.Context,
		excludeOneShot, excludeAutomated bool,
		sortBy string,
	) ([]db.FavoriteProject, error)
	AddFavoriteProject(ctx context.Context, projectName string) error
	RemoveFavoriteProject(ctx context.Context, projectName string) error
	BulkUpdateFavoriteProjects(ctx context.Context, add, remove []string) error
	ExportFavoriteProjects(ctx context.Context) (db.FavoriteProjectsSnapshot, error)
	ImportFavoriteProjects(
		ctx context.Context,
		projects []string,
		mode string,
	) (db.FavoriteProjectsImportResult, error)
}

func (s *Server) favoriteProjectStore() (favoriteProjectStore, error) {
	store, ok := s.db.(favoriteProjectStore)
	if !ok {
		return nil, apiError(http.StatusNotImplemented, "favorite projects are only supported on local SQLite archives")
	}
	return store, nil
}

func (s *Server) registerFavoriteProjectRoutes() {
	group := huma.NewGroup(s.api, "/api/v1")
	configureRouteGroup(group, "FavoriteProjects")
	// Keep fork-only endpoints out of the generated OpenAPI contract so
	// frontend/src/lib/api/generated stays 100% clean across upstream rebases.
	group.UseSimpleModifier(func(op *huma.Operation) {
		op.Hidden = true
	})

	s.get(group, "/favorite-projects", "List favorite projects", s.humaListFavoriteProjects)
	s.post(group, "/favorite-projects", "Add favorite project", s.humaAddFavoriteProject)
	s.deleteRoute(group, "/favorite-projects", "Remove favorite project", s.humaRemoveFavoriteProject)
	s.post(group, "/favorite-projects/bulk", "Bulk update favorite projects", s.humaBulkUpdateFavoriteProjects)
	s.get(group, "/favorite-projects/export", "Export favorite projects", s.humaExportFavoriteProjects)
	s.post(group, "/favorite-projects/import", "Import favorite projects", s.humaImportFavoriteProjects)
}

type listFavoriteProjectsInput struct {
	BoolIncludeInput
	Sort string `query:"sort" doc:"Auto sort order: recent (default) or sessions"`
}

type favoriteProjectsResponse struct {
	Projects []db.FavoriteProject `json:"projects"`
}

type addFavoriteProjectInput struct {
	Body struct {
		ProjectName string `json:"project_name" required:"true"`
	}
}

type removeFavoriteProjectInput struct {
	ProjectName string `query:"project_name" required:"true"`
}

type bulkFavoriteProjectsInput struct {
	Body struct {
		Add    []string `json:"add,omitempty"`
		Remove []string `json:"remove,omitempty"`
	}
}

type importFavoriteProjectsInput struct {
	Body struct {
		Mode     string   `json:"mode,omitempty"`
		Projects []string `json:"projects" required:"true"`
	}
}

func (s *Server) humaListFavoriteProjects(
	ctx context.Context,
	in *listFavoriteProjectsInput,
) (*jsonOutput[favoriteProjectsResponse], error) {
	store, err := s.favoriteProjectStore()
	if err != nil {
		return nil, err
	}
	sortBy := strings.TrimSpace(in.Sort)
	if sortBy != "" && sortBy != "recent" && sortBy != "sessions" {
		return nil, apiError(http.StatusBadRequest, "sort must be 'recent' or 'sessions'")
	}
	projects, err := store.ListFavoriteProjects(
		ctx,
		!in.IncludeOneShot,
		!in.IncludeAutomated,
		sortBy,
	)
	if err != nil {
		return nil, internalError("list favorite projects", err)
	}
	if projects == nil {
		projects = []db.FavoriteProject{}
	}
	return &jsonOutput[favoriteProjectsResponse]{
		Body: favoriteProjectsResponse{Projects: projects},
	}, nil
}

func (s *Server) humaAddFavoriteProject(
	ctx context.Context,
	in *addFavoriteProjectInput,
) (*noContentOutput, error) {
	store, err := s.favoriteProjectStore()
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Body.ProjectName)
	if name == "" {
		return nil, apiError(http.StatusBadRequest, "project_name is required")
	}
	if err := store.AddFavoriteProject(ctx, name); err != nil {
		if handled := handleHumaReadOnly(err); handled != nil {
			return nil, handled
		}
		return nil, internalError("add favorite project", err)
	}
	return &noContentOutput{Status: http.StatusNoContent}, nil
}

func (s *Server) humaRemoveFavoriteProject(
	ctx context.Context,
	in *removeFavoriteProjectInput,
) (*noContentOutput, error) {
	store, err := s.favoriteProjectStore()
	if err != nil {
		return nil, err
	}
	if err := store.RemoveFavoriteProject(ctx, in.ProjectName); err != nil {
		if handled := handleHumaReadOnly(err); handled != nil {
			return nil, handled
		}
		return nil, internalError("remove favorite project", err)
	}
	return &noContentOutput{Status: http.StatusNoContent}, nil
}

func (s *Server) humaBulkUpdateFavoriteProjects(
	ctx context.Context,
	in *bulkFavoriteProjectsInput,
) (*noContentOutput, error) {
	store, err := s.favoriteProjectStore()
	if err != nil {
		return nil, err
	}
	if len(in.Body.Add) == 0 && len(in.Body.Remove) == 0 {
		return &noContentOutput{Status: http.StatusNoContent}, nil
	}
	if err := store.BulkUpdateFavoriteProjects(ctx, in.Body.Add, in.Body.Remove); err != nil {
		if handled := handleHumaReadOnly(err); handled != nil {
			return nil, handled
		}
		return nil, internalError("bulk update favorite projects", err)
	}
	return &noContentOutput{Status: http.StatusNoContent}, nil
}

func (s *Server) humaExportFavoriteProjects(
	ctx context.Context,
	_ *emptyInput,
) (*jsonOutput[db.FavoriteProjectsSnapshot], error) {
	store, err := s.favoriteProjectStore()
	if err != nil {
		return nil, err
	}
	snap, err := store.ExportFavoriteProjects(ctx)
	if err != nil {
		return nil, internalError("export favorite projects", err)
	}
	return &jsonOutput[db.FavoriteProjectsSnapshot]{Body: snap}, nil
}

func (s *Server) humaImportFavoriteProjects(
	ctx context.Context,
	in *importFavoriteProjectsInput,
) (*jsonOutput[db.FavoriteProjectsImportResult], error) {
	store, err := s.favoriteProjectStore()
	if err != nil {
		return nil, err
	}
	mode := strings.TrimSpace(in.Body.Mode)
	if mode == "" {
		mode = "merge"
	}
	if mode != "merge" && mode != "replace" {
		return nil, apiError(http.StatusBadRequest, "mode must be 'merge' or 'replace'")
	}
	res, err := store.ImportFavoriteProjects(ctx, in.Body.Projects, mode)
	if err != nil {
		if handled := handleHumaReadOnly(err); handled != nil {
			return nil, handled
		}
		return nil, internalError("import favorite projects", err)
	}
	return &jsonOutput[db.FavoriteProjectsImportResult]{Body: res}, nil
}
