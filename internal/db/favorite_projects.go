package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const createFavoriteProjectsTableSQL = `
CREATE TABLE IF NOT EXISTS favorite_projects (
	project_name TEXT PRIMARY KEY,
	created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
)`

// FavoriteProject represents a user-favorited project enriched with live
// session counts and latest activity under the requested visibility filters.
type FavoriteProject struct {
	Name         string  `json:"name"`
	CreatedAt    string  `json:"created_at"`
	SessionCount int     `json:"session_count"`
	LastActivity *string `json:"last_activity,omitempty"`
	Stale        bool    `json:"stale"`
}

// FavoriteProjectsSnapshot is the portable JSON format used for local
// export and import in Settings.
type FavoriteProjectsSnapshot struct {
	Version    int      `json:"version"`
	ExportedAt string   `json:"exported_at"`
	Projects   []string `json:"projects"`
}

// FavoriteProjectsImportResult summarizes an import operation.
type FavoriteProjectsImportResult struct {
	Added   int `json:"added"`
	Removed int `json:"removed"`
	Skipped int `json:"skipped"`
	Total   int `json:"total"`
}

func (db *DB) ensureFavoriteProjectsTableLocked(ctx context.Context) error {
	if db.readOnly {
		return ErrReadOnly
	}
	if _, err := db.getWriter().Exec(ctx, createFavoriteProjectsTableSQL); err != nil {
		return fmt.Errorf("ensuring favorite_projects table: %w", err)
	}
	return nil
}

func (db *DB) hasFavoriteProjectsTable(ctx context.Context) (bool, error) {
	var name string
	err := db.getReader().QueryRowContext(
		ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'favorite_projects'`,
	).Scan(&name)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking favorite_projects table: %w", err)
	}
	return true, nil
}

// ListFavoriteProjects returns all favorited projects enriched with visible
// session counts and last activity, sorted automatically by recent activity
// ("recent", default) or session count ("sessions").
func (db *DB) ListFavoriteProjects(
	ctx context.Context,
	excludeOneShot, excludeAutomated bool,
	sortBy string,
) ([]FavoriteProject, error) {
	exists, err := db.hasFavoriteProjectsTable(ctx)
	if err != nil {
		return nil, err
	}
	if !exists {
		return []FavoriteProject{}, nil
	}

	visClause := `WHERE message_count > 0
		  AND relationship_type NOT IN ('subagent', 'fork')
		  AND deleted_at IS NULL`
	if excludeOneShot {
		if !excludeAutomated {
			visClause += " AND (user_message_count > 1 OR is_automated = 1)"
		} else {
			visClause += " AND user_message_count > 1"
		}
	}
	if excludeAutomated {
		visClause += " AND is_automated = 0"
	}

	orderClause := `ORDER BY COALESCE(agg.last_activity, '') DESC, COALESCE(agg.session_count, 0) DESC, fp.project_name ASC`
	if sortBy == "sessions" {
		orderClause = `ORDER BY COALESCE(agg.session_count, 0) DESC, COALESCE(agg.last_activity, '') DESC, fp.project_name ASC`
	}

	q := `SELECT
			fp.project_name,
			fp.created_at,
			COALESCE(agg.session_count, 0) AS session_count,
			agg.last_activity
		FROM favorite_projects fp
		LEFT JOIN (
			SELECT
				project,
				COUNT(*) AS session_count,
				MAX(COALESCE(ended_at, started_at, created_at)) AS last_activity
			FROM sessions
			` + visClause + `
			GROUP BY project
		) agg ON agg.project = fp.project_name
		` + orderClause

	rows, err := db.getReader().QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("listing favorite projects: %w", err)
	}
	defer rows.Close()

	favorites := []FavoriteProject{}
	for rows.Next() {
		var fp FavoriteProject
		var lastAct sql.NullString
		if err := rows.Scan(&fp.Name, &fp.CreatedAt, &fp.SessionCount, &lastAct); err != nil {
			return nil, fmt.Errorf("scanning favorite project: %w", err)
		}
		if lastAct.Valid && lastAct.String != "" {
			v := lastAct.String
			fp.LastActivity = &v
		}
		fp.Stale = fp.SessionCount == 0
		favorites = append(favorites, fp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return favorites, nil
}

// AddFavoriteProject marks a project name as favorited (idempotent).
func (db *DB) AddFavoriteProject(ctx context.Context, projectName string) error {
	name := strings.TrimSpace(projectName)
	if name == "" {
		return fmt.Errorf("project name must not be empty")
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.ensureFavoriteProjectsTableLocked(ctx); err != nil {
		return err
	}
	if _, err := db.getWriter().Exec(
		ctx,
		`INSERT OR IGNORE INTO favorite_projects (project_name) VALUES (?)`,
		name,
	); err != nil {
		return fmt.Errorf("adding favorite project %q: %w", name, err)
	}
	return nil
}

// RemoveFavoriteProject removes a project name from favorites (idempotent).
func (db *DB) RemoveFavoriteProject(ctx context.Context, projectName string) error {
	name := strings.TrimSpace(projectName)
	if name == "" {
		return nil
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.ensureFavoriteProjectsTableLocked(ctx); err != nil {
		return err
	}
	if _, err := db.getWriter().Exec(
		ctx,
		`DELETE FROM favorite_projects WHERE project_name = ?`,
		name,
	); err != nil {
		return fmt.Errorf("removing favorite project %q: %w", name, err)
	}
	return nil
}

// BulkUpdateFavoriteProjects adds and/or removes multiple project names in one transaction.
func (db *DB) BulkUpdateFavoriteProjects(
	ctx context.Context,
	add, remove []string,
) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.ensureFavoriteProjectsTableLocked(ctx); err != nil {
		return err
	}
	tx, err := db.getWriter().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin favorite projects bulk tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, raw := range add {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO favorite_projects (project_name) VALUES (?)`,
			name,
		); err != nil {
			return fmt.Errorf("bulk adding favorite project %q: %w", name, err)
		}
	}
	for _, raw := range remove {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, err := tx.ExecContext(
			ctx,
			`DELETE FROM favorite_projects WHERE project_name = ?`,
			name,
		); err != nil {
			return fmt.Errorf("bulk removing favorite project %q: %w", name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit favorite projects bulk tx: %w", err)
	}
	return nil
}

// ExportFavoriteProjects returns a portable snapshot of all favorited project names.
func (db *DB) ExportFavoriteProjects(ctx context.Context) (FavoriteProjectsSnapshot, error) {
	snap := FavoriteProjectsSnapshot{
		Version:    1,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Projects:   []string{},
	}
	exists, err := db.hasFavoriteProjectsTable(ctx)
	if err != nil {
		return snap, err
	}
	if !exists {
		return snap, nil
	}
	rows, err := db.getReader().QueryContext(
		ctx,
		`SELECT project_name FROM favorite_projects ORDER BY project_name ASC`,
	)
	if err != nil {
		return snap, fmt.Errorf("exporting favorite projects: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return snap, fmt.Errorf("scanning exported favorite project: %w", err)
		}
		snap.Projects = append(snap.Projects, name)
	}
	return snap, rows.Err()
}

// ImportFavoriteProjects imports a list of project names using "merge" (default)
// or "replace" mode.
func (db *DB) ImportFavoriteProjects(
	ctx context.Context,
	projects []string,
	mode string,
) (FavoriteProjectsImportResult, error) {
	if mode == "" {
		mode = "merge"
	}
	if mode != "merge" && mode != "replace" {
		return FavoriteProjectsImportResult{}, fmt.Errorf("unsupported import mode %q (want merge or replace)", mode)
	}

	// Deduplicate and drop empty names while preserving order.
	seen := make(map[string]struct{}, len(projects))
	cleaned := make([]string, 0, len(projects))
	for _, raw := range projects {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		cleaned = append(cleaned, name)
	}

	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.ensureFavoriteProjectsTableLocked(ctx); err != nil {
		return FavoriteProjectsImportResult{}, err
	}

	tx, err := db.getWriter().BeginTx(ctx, nil)
	if err != nil {
		return FavoriteProjectsImportResult{}, fmt.Errorf("begin import favorite projects tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Snapshot existing set inside tx for accurate diff counts.
	existing := map[string]struct{}{}
	rows, err := tx.QueryContext(ctx, `SELECT project_name FROM favorite_projects`)
	if err != nil {
		return FavoriteProjectsImportResult{}, fmt.Errorf("reading existing favorite projects: %w", err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return FavoriteProjectsImportResult{}, fmt.Errorf("scanning existing favorite project: %w", err)
		}
		existing[name] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return FavoriteProjectsImportResult{}, err
	}
	rows.Close()

	var result FavoriteProjectsImportResult
	if mode == "replace" {
		for name := range existing {
			if _, keep := seen[name]; !keep {
				if _, err := tx.ExecContext(
					ctx,
					`DELETE FROM favorite_projects WHERE project_name = ?`,
					name,
				); err != nil {
					return FavoriteProjectsImportResult{}, fmt.Errorf("removing favorite project %q: %w", name, err)
				}
				result.Removed++
			}
		}
	}

	for _, name := range cleaned {
		if _, already := existing[name]; already {
			result.Skipped++
			continue
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO favorite_projects (project_name) VALUES (?)`,
			name,
		); err != nil {
			return FavoriteProjectsImportResult{}, fmt.Errorf("inserting favorite project %q: %w", name, err)
		}
		result.Added++
	}

	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM favorite_projects`).Scan(&result.Total); err != nil {
		return FavoriteProjectsImportResult{}, fmt.Errorf("counting favorite projects: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return FavoriteProjectsImportResult{}, fmt.Errorf("commit import favorite projects tx: %w", err)
	}
	return result, nil
}
