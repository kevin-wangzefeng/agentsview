package artifact

import (
	"strings"

	"go.kenn.io/agentsview/internal/db"
)

func artifactGlobalSessionID(origin, id string) string {
	if strings.HasPrefix(id, origin+"~") {
		return id
	}
	return origin + "~" + id
}

// Native IDs remain the artifact wire contract. The archive may now qualify its
// own IDs, but publication must not apply the origin twice.
func nativeArtifactSession(origin string, sess *db.Session, messages []db.Message) (*db.Session, []db.Message, error) {
	if !strings.Contains(sess.ID, "~") {
		return sess, messages, nil
	}
	if !strings.HasPrefix(sess.ID, origin+"~") {
		return nil, nil, rejectArtifactExportf("native session ID namespace differs from artifact origin")
	}
	strip := func(id string) string { return strings.TrimPrefix(id, origin+"~") }
	copySession := *sess
	copySession.ID = strip(sess.ID)
	if sess.ParentSessionID != nil {
		id := strip(*sess.ParentSessionID)
		copySession.ParentSessionID = &id
	}
	if sess.ParserParentSessionID != nil {
		id := strip(*sess.ParserParentSessionID)
		copySession.ParserParentSessionID = &id
	}
	// The loader returns fresh slices. Keep callers' session row untouched.
	for i := range messages {
		messages[i].SessionID = strip(messages[i].SessionID)
		for j := range messages[i].ToolCalls {
			call := &messages[i].ToolCalls[j]
			call.SessionID = strip(call.SessionID)
			call.SubagentSessionID = strip(call.SubagentSessionID)
			for k := range call.ResultEvents {
				call.ResultEvents[k].SubagentSessionID = strip(call.ResultEvents[k].SubagentSessionID)
			}
		}
	}
	return &copySession, messages, nil
}
