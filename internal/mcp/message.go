package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// request encodes an outgoing JSON-RPC message: a request with an ID or a
// notification without one.
type request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// sanitize turns a name into the tool-name prefix alphabet [A-Za-z0-9_-].
func sanitize(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "server"
	}
	return strings.ToLower(b.String())
}

// serverEnv copies only runtime and profile variables. os/exec uses the
// last value for each name, so explicit server configuration takes priority.
func serverEnv(extra []string) []string {
	names := []string{
		"PATH", "HOME", "USER", "LANG", "LC_ALL", "TMPDIR", "TMP", "TEMP",
		"USERPROFILE", "SystemRoot", "ComSpec", "PATHEXT", "LOCALAPPDATA", "APPDATA",
	}
	env := make([]string, 0, len(names)+len(extra))
	for _, name := range names {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return append(env, extra...)
}

// renderContent converts MCP call content items to text. Text items are
// joined; images, audio and resources become size notes, since raw base64
// pixels are useless to a text model and would flood the conversation.
func renderContent(items []json.RawMessage) (string, error) {
	var parts []string
	for _, raw := range items {
		var item struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			MimeType string `json:"mimeType"`
			URI      string `json:"uri"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			continue
		}
		switch item.Type {
		case "text":
			parts = append(parts, item.Text)
		case "image", "audio", "resource":
			size := len(raw)
			if item.URI != "" {
				parts = append(parts, fmt.Sprintf("[%s resource: %s]", item.Type, item.URI))
			} else {
				parts = append(parts, fmt.Sprintf("[%s: %s, %d bytes; not rendered as text]", item.Type, item.MimeType, size))
			}
		default:
			parts = append(parts, fmt.Sprintf("[unhandled content type %q]", item.Type))
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	return joinText(parts...), nil
}

// compactJSON minifies a JSON value for insertion into tool results.
func compactJSON(raw json.RawMessage) []byte {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return raw
	}
	return buf.Bytes()
}

// bound caps output at maxText without cutting a rune.
func bound(text string) string {
	const marker = "\n[mcp output truncated]"
	if len(text) <= maxText {
		return text
	}
	end := maxText - len(marker)
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + marker
}

// diagnosticTail retains only the most recent stderr bytes. Read it after
// cmd.Wait has finished draining stderr.
type diagnosticTail struct {
	data [stderrTail]byte
	size int
}

func (t *diagnosticTail) Write(p []byte) (int, error) {
	n := len(p)
	if n >= len(t.data) {
		copy(t.data[:], p[n-len(t.data):])
		t.size = len(t.data)
		return n, nil
	}
	if overflow := t.size + n - len(t.data); overflow > 0 {
		t.size = copy(t.data[:], t.data[overflow:t.size])
	}
	t.size += copy(t.data[t.size:], p)
	return n, nil
}

func (t *diagnosticTail) text() string {
	raw := t.data[:t.size]
	for len(raw) > 0 && !utf8.RuneStart(raw[0]) {
		raw = raw[1:]
	}
	return strings.TrimSpace(string(raw))
}

// joinText merges parts with a blank line between them, unicode-safe.
func joinText(parts ...string) string {
	var b strings.Builder
	for i, part := range parts {
		if i > 0 && part != "" {
			b.WriteString("\n\n")
		}
		b.WriteString(part)
	}
	return b.String()
}

func firstLine(text string) string {
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		line := strings.TrimSpace(text[:i])
		if line != "" {
			return line
		}
	}
	return strings.TrimSpace(text)
}
