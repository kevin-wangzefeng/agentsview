package sync

import (
	"context"
	"strings"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
)

func (e *Engine) isLocalSessionID(ctx context.Context, id string) bool {
	host, _ := parser.StripHostPrefix(id)
	if host == "" {
		return !e.localNamespace
	}
	if e.idPrefix != host+"~" {
		return false
	}
	session, err := e.db.GetSession(ctx, id)
	if err != nil {
		return false
	}
	if session == nil {
		return e.db.IsLocalSession(ctx, db.Session{ID: id, Machine: e.machine})
	}
	return e.db.IsLocalSession(ctx, *session)
}

// A local namespace qualifies only native IDs; foreign sources already own
// their namespace. Remote materialization retains its existing prefix contract.
func (e *Engine) prefixedSessionID(id string) string {
	if e.localNamespace && strings.Contains(id, "~") {
		return id
	}
	return applyIDPrefixToID(e.idPrefix, id)
}
