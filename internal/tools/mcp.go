package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"gcoder/internal/mcp"
	"gcoder/internal/provider/deepseek"
)

// MCP bridges one or more stdio MCP servers into the tool registry. Server
// tools are exposed as mcp_<server>_<tool> names and dispatched through the
// server's tools/call method. The flattened schema list is built once at
// session start so the model-facing tool order stays stable.
type MCP struct {
	servers []*mcp.Server
	calls   map[string]mcpCall
	tools   []deepseek.Tool
}

type mcpCall struct {
	server *mcp.Server
	tool   string
}

// NewMCP validates names, loads every server's tool list and flattens the
// schemas. It requires at least one server and rejects duplicate
// display names or colliding generated tool names.
func NewMCP(servers []*mcp.Server) (*MCP, error) {
	if len(servers) == 0 {
		return nil, errors.New("mcp: no servers configured")
	}
	m := &MCP{servers: servers, calls: make(map[string]mcpCall)}
	seen := make(map[string]string)
	for _, server := range servers {
		tag := server.Name()
		if other, ok := seen[tag]; ok {
			return nil, fmt.Errorf("mcp: duplicate server name %q (also used by %q)", tag, other)
		}
		seen[tag] = server.Command()
		for _, tool := range server.List() {
			name := mcpToolName(tag, tool.Name)
			if prev, ok := m.calls[name]; ok {
				return nil, fmt.Errorf("mcp: tool name collision %q between %q and %q", name, prev.server.Name(), tag)
			}
			m.calls[name] = mcpCall{server: server, tool: tool.Name}
			parameters := tool.InputSchema
			if len(parameters) == 0 || !json.Valid(parameters) {
				parameters = json.RawMessage(`{"type":"object"}`)
			}
			m.tools = append(m.tools, deepseek.Tool{
				Type: "function",
				Function: deepseek.Definition{
					Name:        name,
					Description: tool.Description,
					Parameters:  parameters,
				},
			})
		}
	}
	sort.Slice(m.tools, func(i, j int) bool { return m.tools[i].Function.Name < m.tools[j].Function.Name })
	return m, nil
}

// Tools returns the flattened schemas in stable order.
func (m *MCP) Tools() []deepseek.Tool {
	out := make([]deepseek.Tool, len(m.tools))
	copy(out, m.tools)
	return out
}

// Run executes one namespaced tool call through its server.
func (m *MCP) Run(ctx context.Context, function deepseek.Function) (string, error) {
	call, ok := m.calls[function.Name]
	if !ok {
		if strings.HasPrefix(function.Name, "mcp_") {
			return "", fmt.Errorf("no mcp server provides tool %q", function.Name)
		}
		return "", fmt.Errorf("unknown tool %q", function.Name)
	}
	arguments := json.RawMessage(function.Arguments)
	if len(arguments) == 0 {
		arguments = json.RawMessage("{}")
	}
	return call.server.Call(ctx, call.tool, arguments)
}

// mcpToolName builds the stable flat name for one server tool.
func mcpToolName(server, tool string) string {
	return "mcp_" + cleanName(server) + "_" + cleanName(tool)
}

// cleanName keeps only [A-Za-z0-9_-], replacing anything else with _.
func cleanName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "tool"
	}
	return b.String()
}
