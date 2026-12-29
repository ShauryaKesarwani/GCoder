package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gcoder/internal/mcptest"
	"gcoder/internal/provider/deepseek"
)

const helperEnv = "GC_MCP_HELPER"

// TestMain switches this test binary into the fake MCP server when the
// --mcp end-to-end test below spawns it as an external server.
func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "1" {
		mcptest.Serve(os.Stdin, os.Stdout)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestMCPEndToEnd drives the real CLI path: config parses MCP_SERVERS, the
// harness starts the server, the model sees the mcp_* schema, calls it, and
// the result comes back through the tool message and final answer.
func TestMCPEndToEnd(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("STATE_DIR", t.TempDir())
	t.Setenv("THINKING", "auto")
	t.Setenv("MCP_SERVERS", jsonServer(t))
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req deepseek.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		schemas := make(map[string]bool)
		for _, tool := range req.Tools {
			schemas[tool.Function.Name] = true
		}
		if len(req.Messages) == 2 {
			if !schemas["mcp_fake_echo"] {
				t.Errorf("mcp tool schema missing from request: %v", schemas)
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"type":"function","id":"tool1","function":{"name":"mcp_fake_echo","arguments":"{\"text\":\"cli\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":12,"completion_tokens":8}}`)
			return
		}
		if len(req.Messages) != 4 || req.Messages[3].CallID != "tool1" || req.Messages[3].Content != "hello cli" {
			t.Errorf("unexpected tool result message: %+v", req.Messages[3])
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":16,"completion_tokens":4}}`)
	}))
	defer model.Close()

	var progress, answer bytes.Buffer
	err := run(t.Context(), []string{
		"run",
		"--workspace", workspace,
		"--prompt", "use the browser tool",
		"--base-url", model.URL,
	}, strings.NewReader(""), &answer, &progress)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(answer.String()) != "done" {
		t.Fatalf("final answer %q", answer.String())
	}
	if !strings.Contains(progress.String(), "mcp tools: fake (6 tools)") {
		t.Fatalf("startup progress missing mcp tool count:\n%s", progress.String())
	}
}

func jsonServer(t *testing.T) string {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"fake": map[string]any{
			"command": os.Args[0],
			"env":     []string{helperEnv + "=1"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}
