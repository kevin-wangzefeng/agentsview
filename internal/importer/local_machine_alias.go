package importer

import (
	"context"
	"strings"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
)

func namespaceLocalImport(ctx context.Context, store db.Store, result *parser.ParseResult) error {
	local, ok := store.(*db.DB)
	if !ok {
		return nil
	}
	alias, err := local.LocalMachineAlias(ctx)
	if err != nil {
		return err
	}
	if alias == "" {
		return nil
	}
	prefix := func(id string) string {
		if id == "" || strings.Contains(id, "~") {
			return id
		}
		return alias + "~" + id
	}
	result.Session.ID = prefix(result.Session.ID)
	result.Session.ParentSessionID = prefix(result.Session.ParentSessionID)
	for i := range result.Messages {
		for j := range result.Messages[i].ToolCalls {
			call := &result.Messages[i].ToolCalls[j]
			call.SubagentSessionID = prefix(call.SubagentSessionID)
			for k := range call.ResultEvents {
				call.ResultEvents[k].SubagentSessionID = prefix(call.ResultEvents[k].SubagentSessionID)
			}
		}
	}
	return nil
}
