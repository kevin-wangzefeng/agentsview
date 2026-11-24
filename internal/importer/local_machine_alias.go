package importer

import (
	"context"
	"strings"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
)

// importNamespace qualifies native IDs at the archive boundary while leaving
// IDs already attributed to another source intact.
type importNamespace string

func readImportNamespace(ctx context.Context, store db.Store) (importNamespace, error) {
	local, ok := store.(interface {
		LocalMachineAlias(context.Context) (string, error)
	})
	if !ok {
		return "", nil
	}
	alias, err := local.LocalMachineAlias(ctx)
	return importNamespace(alias), err
}

func (n importNamespace) sessionID(id string) string {
	if n == "" || id == "" || strings.Contains(id, "~") {
		return id
	}
	return string(n) + "~" + id
}

func (n importNamespace) apply(result *parser.ParseResult) {
	if n == "" {
		return
	}
	result.Session.ID = n.sessionID(result.Session.ID)
	result.Session.ParentSessionID = n.sessionID(result.Session.ParentSessionID)
	for i := range result.Messages {
		for j := range result.Messages[i].ToolCalls {
			call := &result.Messages[i].ToolCalls[j]
			call.SubagentSessionID = n.sessionID(call.SubagentSessionID)
			for k := range call.ResultEvents {
				call.ResultEvents[k].SubagentSessionID = n.sessionID(call.ResultEvents[k].SubagentSessionID)
			}
		}
	}
}

func namespaceLocalImport(ctx context.Context, store db.Store, result *parser.ParseResult) error {
	namespace, err := readImportNamespace(ctx, store)
	if err != nil {
		return err
	}
	namespace.apply(result)
	return nil
}
