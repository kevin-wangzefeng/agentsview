package importer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
)

// ImportGeminiApps reads a Google Takeout Gemini Apps HTML export and upserts
// each Prompted activity through the shared import persistence path.
func ImportGeminiApps(
	ctx context.Context,
	store db.Store,
	root string,
	cb *ImportCallbacks,
	machine ...string,
) (stats ImportStats, retErr error) {
	fts := newLazyFTS(ctx, store, cb.indexing)
	defer func() {
		if err := fts.restore(ctx); err != nil {
			retErr = errors.Join(retErr, err)
		}
	}()

	provider, ok := parser.NewProvider(
		parser.AgentGeminiApps, parser.ProviderConfig{},
	)
	if !ok {
		return stats, errors.New("gemini apps provider unavailable")
	}
	exporter, ok := provider.(parser.GeminiAppsExportParser)
	if !ok {
		return stats, errors.New("gemini apps provider does not support exports")
	}

	parseSummary, err := exporter.ParseGeminiAppsExport(
		root,
		func(result parser.ParseResult) error {
			if err := ctx.Err(); err != nil {
				return err
			}

			if err := namespaceLocalImport(ctx, store, &result); err != nil {
				return err
			}
			result.Session.Machine = resolvedImportMachine(
				result.Session.Machine, machine,
			)
			if strings.Contains(result.Session.ID, "gemini-apps:conversation:") {
				if err := mergeGeminiAppsStoredTurns(ctx, store, &result); err != nil {
					return err
				}
			}
			status, err := upsertConversation(
				ctx, store, result, fts, claudeAIMessages, sameMessages,
			)
			stats.record(result.Session.ID, status, err)
			cb.progress(stats)
			return nil
		},
	)
	stats.Skipped += parseSummary.Skipped
	stats.Errors += parseSummary.Errors
	retErr = err
	return
}

// Independent ZIP imports may contain different windows of the same conversation.
// Preserve already archived turns before the shared replacement write.
func mergeGeminiAppsStoredTurns(ctx context.Context, store db.Store, result *parser.ParseResult) error {
	old, err := store.GetAllMessages(ctx, result.Session.ID)
	if err != nil {
		return err
	}
	var stored []parser.ParsedMessage
	for _, m := range old {
		ts, err := time.Parse(time.RFC3339Nano, m.Timestamp)
		if err != nil {
			return fmt.Errorf("stored Gemini Apps timestamp: %w", err)
		}
		stored = append(stored, parser.ParsedMessage{Role: parser.RoleType(m.Role), Content: m.Content, Timestamp: ts, ContentLength: len(m.Content)})
	}
	result.Messages = append(stored, result.Messages...)
	return parser.NormalizeGeminiAppsConversation(result)
}
