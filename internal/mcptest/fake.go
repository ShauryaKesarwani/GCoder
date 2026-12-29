// Package mcptest provides a tiny in-process MCP server over stdio used by
// the mcp and tools test binaries (spawned via the GC_MCP_HELPER env var).
// It implements initialize, initialized, tools/list and tools/call with a
// small set of deterministic tools.
package mcptest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
)

// Serve runs the fake server until stdin closes. Behavior switches:
//   - GC_MCP_BAD_VERSION=1 answers initialize with an old protocol version
//   - GC_MCP_STOP_READING=1 stops reading stdin after tools/list
//   - GC_MCP_SLOW=1 makes the "slow" tool sleep before answering
func Serve(r io.Reader, w io.Writer) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	write := func(v any) {
		payload, err := json.Marshal(v)
		if err != nil {
			return
		}
		fmt.Fprintf(w, "%s\n", payload)
		if f, ok := w.(interface{ Flush() error }); ok {
			_ = f.Flush()
		}
	}
	for scanner.Scan() {
		var req struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil || req.Method == "" {
			continue // notifications have IDs too; requests always carry a method
		}
		switch req.Method {
		case "initialize":
			version := "2025-03-26"
			if os.Getenv("GC_MCP_BAD_VERSION") == "1" {
				version = "1999-01-01"
			}
			write(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{
					"protocolVersion": version,
					"capabilities":    map[string]any{"tools": map[string]any{}},
					"serverInfo":      map[string]any{"name": "fake", "version": "1.0"},
				},
			})
		case "notifications/initialized":
			// no reply
		case "tools/list":
			write(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{
					"tools": []map[string]any{
						{
							"name":        "echo",
							"description": "Return the text argument",
							"inputSchema": map[string]any{
								"type":     "object",
								"required": []string{"text"},
								"properties": map[string]any{
									"text": map[string]any{"type": "string"},
								},
							},
						},
						{
							"name":        "fail",
							"description": "Always fail",
							"inputSchema": map[string]any{"type": "object"},
						},
						{
							"name":        "image",
							"description": "Return an image",
							"inputSchema": map[string]any{"type": "object"},
						},
						{
							"name":        "structured",
							"description": "Return structured content",
							"inputSchema": map[string]any{"type": "object"},
						},
						{
							"name":        "notify",
							"description": "Emit a log notification before answering",
							"inputSchema": map[string]any{"type": "object"},
						},
						{
							"name":        "slow",
							"description": "Sleep forever (used for timeout tests)",
							"inputSchema": map[string]any{"type": "object"},
						},
					},
				},
			})
			if os.Getenv("GC_MCP_STOP_READING") == "1" {
				time.Sleep(15 * time.Second)
				return
			}
		case "tools/call":
			var params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &params)
			if params.Name == "notify" {
				write(map[string]any{"jsonrpc": "2.0", "method": "notifications/message", "params": map[string]any{"level": "info", "data": "hello from fake"}})
			}
			if params.Name == "slow" {
				if os.Getenv("GC_MCP_SLOW") == "1" {
					time.Sleep(30 * time.Second)
				} else {
					time.Sleep(5 * time.Second)
				}
			}
			reply := map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{}}
			switch params.Name {
			case "echo":
				var args struct{ Text string }
				_ = json.Unmarshal(params.Arguments, &args)
				reply["result"] = map[string]any{"content": []map[string]any{{"type": "text", "text": "hello " + args.Text}}}
			case "fail":
				reply["result"] = map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": "boom\nmore detail"}},
				}
			case "image":
				reply["result"] = map[string]any{"content": []map[string]any{{"type": "image", "mimeType": "image/png", "data": "AAAA"}}}
			case "structured":
				reply["result"] = map[string]any{
					"content":           []map[string]any{},
					"structuredContent": map[string]any{"ok": true, "n": 3},
				}
			case "notify":
				reply["result"] = map[string]any{"content": []map[string]any{{"type": "text", "text": "answered"}}}
			case "slow":
				reply["result"] = map[string]any{"content": []map[string]any{{"type": "text", "text": "woke"}}}
			default:
				reply["error"] = map[string]any{"code": -32601, "message": "unknown tool: " + params.Name}
			}
			write(reply)
		}
	}
}
