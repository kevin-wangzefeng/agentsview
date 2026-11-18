package parser

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// This is the versioned webpage-export format, not Google Takeout JSON.
type geminiJSONKey struct {
	AccountID      string `json:"accountId"`
	ConversationID string `json:"conversationId"`
}
type geminiJSONAsset struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	SourceURI string `json:"sourceUri"`
	Document  *struct {
		ContentMarkdown string `json:"contentMarkdown"`
	} `json:"document"`
}
type geminiJSONCitation struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}
type geminiJSONMessage struct {
	ID            string               `json:"id"`
	Role          string               `json:"role"`
	Content       []geminiJSONNode     `json:"content"`
	Timestamp     int64                `json:"timestamp"`
	AttachmentIDs []string             `json:"attachmentIds"`
	Citations     []geminiJSONCitation `json:"citations"`
}
type geminiJSONNode struct {
	Type       string           `json:"type"`
	Text       string           `json:"text"`
	Code       string           `json:"code"`
	Source     string           `json:"source"`
	Href       string           `json:"href"`
	Label      string           `json:"label"`
	CitationID string           `json:"citationId"`
	Level      int              `json:"level"`
	Ordered    bool             `json:"ordered"`
	Start      int              `json:"start"`
	Children   []geminiJSONNode `json:"children"`
	Blocks     []geminiJSONNode `json:"blocks"`
	Items      []geminiJSONNode `json:"items"`
	HeaderRows []geminiJSONNode `json:"headerRows"`
	Rows       []geminiJSONNode `json:"rows"`
	Cells      []geminiJSONNode `json:"cells"`
}
type geminiJSONDocument struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	Account struct {
		ID                string `json:"id"`
		ProviderAccountID string `json:"providerAccountId"`
	} `json:"account"`
	Conversation struct {
		Index struct {
			Key   geminiJSONKey `json:"key"`
			Title string        `json:"title"`
		} `json:"index"`
		Detail struct {
			Key      geminiJSONKey       `json:"key"`
			Messages []geminiJSONMessage `json:"messages"`
			Assets   []geminiJSONAsset   `json:"assets"`
			Quality  struct {
				Status string `json:"status"`
			} `json:"quality"`
		} `json:"detail"`
	} `json:"conversation"`
	Resources map[string]string `json:"resources"`
}
type geminiJSONPlanned struct{ Result ParseResult }

// Preflight every recognized document before emitting any database writes.
func planGeminiJSONExport(root string) ([]geminiJSONPlanned, bool, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, false, fmt.Errorf("stat import source: %w", err)
	}
	var paths []string
	if !info.IsDir() {
		if strings.EqualFold(filepath.Ext(root), ".json") {
			paths = []string{root}
		}
	} else {
		// Unified webpage exports keep conversation JSON at the top level. Resource
		// subdirectories may contain arbitrary JSON attachments and are not sessions.
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil, false, err
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
				paths = append(paths, filepath.Join(root, entry.Name()))
			}
		}
	}
	if len(paths) == 0 {
		return nil, false, nil
	}
	var results []geminiJSONPlanned
	seen := map[string]bool{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, true, err
		}
		var doc geminiJSONDocument
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, true, fmt.Errorf("Gemini JSON %s: %w", filepath.Base(path), err)
		}
		if doc.Format != "gemini-exporter-domain" {
			return nil, true, fmt.Errorf("unsupported Gemini JSON format in %s", filepath.Base(path))
		}
		result, err := parseGeminiJSONDocument(doc)
		if err != nil {
			return nil, true, fmt.Errorf("Gemini JSON %s: %w", filepath.Base(path), err)
		}
		if seen[result.Session.ID] {
			return nil, true, errors.New("duplicate Gemini JSON conversation identity in input")
		}
		seen[result.Session.ID] = true
		results = append(results, geminiJSONPlanned{Result: result})
	}
	if info.IsDir() {
		htmls, err := geminiAppsHTMLPaths(root)
		if err != nil {
			return nil, true, err
		}
		if len(htmls) > 0 {
			return nil, true, errors.New("mixed Gemini webpage JSON and Takeout HTML input; import sources separately")
		}
	}
	return results, true, nil
}

func parseGeminiJSONDocument(d geminiJSONDocument) (ParseResult, error) {
	var r ParseResult
	detail, index := d.Conversation.Detail, d.Conversation.Index
	if d.Version != 1 {
		return r, errors.New("unsupported Gemini webpage JSON version")
	}
	if d.Account.ID == "" || detail.Key.AccountID != d.Account.ID || index.Key != detail.Key || !geminiAppsConversationIDRE.MatchString(detail.Key.ConversationID) {
		return r, errors.New("invalid or inconsistent Gemini JSON account/conversation keys")
	}
	if detail.Quality.Status != "complete" && detail.Quality.Status != "partial" {
		return r, errors.New("unsupported Gemini JSON quality status")
	}
	account := d.Account.ProviderAccountID
	if account == "" {
		account = d.Account.ID
	}
	hash := sha256.Sum256([]byte(account + "\x00" + detail.Key.ConversationID))
	r.Session = ParsedSession{ID: "gemini-apps:json:" + hex.EncodeToString(hash[:]), Agent: AgentGeminiApps, Machine: "local", Project: "gemini.google.com", SessionName: index.Title, SourceVersion: "gemini-exporter-domain/v1", ExportQuality: detail.Quality.Status}
	assets := map[string]geminiJSONAsset{}
	for _, a := range detail.Assets {
		if a.ID == "" {
			return r, errors.New("empty Gemini JSON asset ID")
		}
		if _, ok := assets[a.ID]; ok {
			return r, errors.New("duplicate Gemini JSON asset ID")
		}
		assets[a.ID] = a
	}
	ids := map[string]bool{}
	for i, m := range detail.Messages {
		if m.ID == "" || ids[m.ID] {
			return r, errors.New("missing or duplicate Gemini JSON message ID")
		}
		ids[m.ID] = true
		if m.Role != "user" && m.Role != "assistant" {
			return r, fmt.Errorf("unsupported Gemini JSON role %q", m.Role)
		}
		if m.Timestamp <= 0 {
			return r, errors.New("invalid Gemini JSON message timestamp")
		}
		ts := time.UnixMilli(m.Timestamp).UTC()
		if i > 0 && ts.Before(r.Messages[i-1].Timestamp) {
			return r, errors.New("Gemini JSON messages are not chronological; original order was not changed")
		}
		body, err := renderGeminiJSONNodes(m.Content)
		if err != nil {
			return r, err
		}
		for _, id := range m.AttachmentIDs {
			a, ok := assets[id]
			if !ok {
				return r, fmt.Errorf("unknown Gemini JSON attachment %q", id)
			}
			name := a.Name
			if name == "" {
				name = a.Kind
			}
			body += "\n\n[Attachment: " + sanitizeGeminiAppsText(name) + "; id=" + id + "]"
			if resource := d.Resources[id]; resource != "" {
				if !filepath.IsLocal(resource) {
					return r, errors.New("nonlocal Gemini JSON resource path")
				}
				body += "\nExport resource: `" + strings.ReplaceAll(resource, "`", "\\`") + "`"
			}
			if u := geminiJSONSafeURL(a.SourceURI); u != "" {
				body += "\nSource: <" + u + ">"
			}
			if a.Document != nil && a.Document.ContentMarkdown != "" {
				body += "\n\n" + sanitizeGeminiAppsText(a.Document.ContentMarkdown)
			}
		}
		for _, c := range m.Citations {
			title := c.Title
			if title == "" {
				title = c.ID
			}
			body += "\n\n[Source " + c.ID + "]: " + sanitizeGeminiAppsText(title)
			if u := geminiJSONSafeURL(c.URL); u != "" {
				body += " <" + u + ">"
			}
		}
		body = strings.TrimSpace(sanitizeGeminiAppsText(body))
		// Preserve even empty/image-only rows as exported; never invent a reply.
		r.Messages = append(r.Messages, ParsedMessage{Ordinal: i, Role: RoleType(m.Role), Content: body, Timestamp: ts, ContentLength: len(body), SourceUUID: m.ID})
		if m.Role == "user" {
			r.Session.UserMessageCount++
			if r.Session.FirstMessage == "" {
				r.Session.FirstMessage = body
			}
		}
	}
	if len(r.Messages) == 0 {
		return r, errors.New("Gemini JSON conversation contains no messages")
	}
	r.Session.MessageCount = len(r.Messages)
	r.Session.StartedAt = r.Messages[0].Timestamp
	r.Session.EndedAt = r.Messages[len(r.Messages)-1].Timestamp
	if r.Session.SessionName == "" {
		r.Session.SessionName = r.Session.FirstMessage
	}
	return r, nil
}

func geminiJSONSafeURL(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return strings.NewReplacer(">", "%3E", "<", "%3C").Replace(u.String())
}

func renderGeminiJSONNodes(nodes []geminiJSONNode) (string, error) {
	var b strings.Builder
	for _, n := range nodes {
		children, err := renderGeminiJSONNodes(n.Children)
		if err != nil {
			return "", err
		}
		blocks, err := renderGeminiJSONNodes(n.Blocks)
		if err != nil {
			return "", err
		}
		var text string
		switch n.Type {
		case "text":
			text = n.Text
		case "lineBreak":
			text = "\n"
		case "paragraph":
			text = children + "\n\n"
		case "heading":
			level := n.Level
			if level < 1 || level > 6 {
				return "", errors.New("invalid Gemini JSON heading level")
			}
			text = strings.Repeat("#", level) + " " + children + "\n\n"
		case "strong":
			text = "**" + children + "**"
		case "emphasis":
			text = "*" + children + "*"
		case "strikethrough":
			text = "~~" + children + "~~"
		case "inlineCode":
			fence := geminiJSONFence(n.Code, "`")
			text = fence + " " + n.Code + " " + fence
		case "code":
			fence := geminiJSONFence(n.Code, "```")
			text = "\n" + fence + "\n" + n.Code + "\n" + fence + "\n\n"
		case "inlineMath":
			text = "$" + n.Source + "$"
		case "math":
			text = "\n$$\n" + n.Source + "\n$$\n\n"
		case "thematicBreak":
			text = "\n---\n\n"
		case "quote":
			text = "> " + strings.ReplaceAll(strings.TrimRight(blocks, "\n"), "\n", "\n> ") + "\n\n"
		case "link":
			if u := geminiJSONSafeURL(n.Href); u != "" {
				text = "[" + children + "](<" + u + ">)"
			} else {
				text = children
			}
		case "citationRef":
			text = n.Label
			if text == "" {
				text = "[" + n.CitationID + "]"
			}
		case "list":
			for i, item := range n.Items {
				itemText, err := renderGeminiJSONNodes(item.Blocks)
				if err != nil {
					return "", err
				}
				prefix := "- "
				if n.Ordered {
					start := n.Start
					if start == 0 {
						start = 1
					}
					prefix = strconv.Itoa(start+i) + ". "
				}
				itemText = strings.TrimRight(itemText, "\n")
				text += prefix + strings.ReplaceAll(itemText, "\n", "\n"+strings.Repeat(" ", len(prefix))) + "\n"
			}
			text += "\n"
		case "table":
			rows := append(append([]geminiJSONNode{}, n.HeaderRows...), n.Rows...)
			width := 0
			for _, row := range rows {
				if len(row.Cells) > width {
					width = len(row.Cells)
				}
			}
			if width == 0 {
				return "", errors.New("empty Gemini JSON table")
			}
			for i, row := range rows {
				var cells []string
				for _, cell := range row.Cells {
					cellText, err := renderGeminiJSONNodes(cell.Children)
					if err != nil {
						return "", err
					}
					cells = append(cells, strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(cellText), "|", "\\|"), "\n", "<br>"))
				}
				for len(cells) < width {
					cells = append(cells, "")
				}
				text += "| " + strings.Join(cells, " | ") + " |\n"
				if i == 0 {
					text += "| " + strings.Repeat("--- | ", width) + "\n"
				}
			}
			text += "\n"
		default:
			return "", fmt.Errorf("unsupported Gemini JSON content node %q", n.Type)
		}
		b.WriteString(text)
	}
	return b.String(), nil
}
func geminiJSONFence(code, minimum string) string {
	fence := minimum
	for strings.Contains(code, fence) {
		fence += "`"
	}
	return fence
}
