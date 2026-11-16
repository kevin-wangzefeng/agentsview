import { codexThreadId, stripIdPrefix } from "./resume.js";

/**
 * Build the URL understood by the Codex Desktop application for a local
 * Codex thread. Remote sessions cannot be opened by a local desktop app.
 */
export function codexDesktopLink(
  agent: string,
  sessionId: string,
  localSource?: boolean,
): string | null {
  if (agent !== "codex" || !(localSource ?? !sessionId.includes("~"))) return null;
  sessionId = sessionId.slice(sessionId.indexOf("~") + 1);

  const threadId = codexThreadId(stripIdPrefix(sessionId, agent));
  if (!threadId) return null;

  return `codex://threads/${encodeURIComponent(threadId)}`;
}
