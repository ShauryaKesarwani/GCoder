package tools

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"gcoder/internal/mcp"
	"gcoder/internal/mcptest"
	"gcoder/internal/provider/deepseek"
)

const helperEnv = "GC_MCP_HELPER"

// TestMain switches this test binary into the fake MCP server when spawned
// by fakeMCP below (exec.Command(os.Args[0]) with the helper flag).
func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "1" {
		mcptest.Serve(os.Stdin, os.Stdout)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeMCP starts the helper as an MCP server and wraps it in a tool set.
func fakeMCP(t *testing.T, name string) *MCP {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"=1")
	server := mcp.New(mcp.Config{Name: name, Command: cmd.Path, Args: cmd.Args, Env: cmd.Env[len(os.Environ()):], Timeout: time.Second})
	if err := server.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })
	set, err := NewMCP([]*mcp.Server{server})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestMCPToolNamesAndOrder(t *testing.T) {
	set := fakeMCP(t, "fake")
	schemas := set.Tools()
	if len(schemas) != 6 {
		t.Fatalf("expected 6 schemas, got %d", len(schemas))
	}
	var previous string
	for _, schema := range schemas {
		name := schema.Function.Name
		if !strings.HasPrefix(name, "mcp_fake_") {
			t.Fatalf("tool name %q not namespaced", name)
		}
		if name <= previous {
			t.Fatalf("schemas not sorted: %q after %q", name, previous)
		}
		previous = name
	}
	if schemas[0].Function.Name != "mcp_fake_echo" {
		t.Fatalf("expected mcp_fake_echo first, got %q", schemas[0].Function.Name)
	}
	if !strings.Contains(schemas[0].Function.Description, "Return the text argument") {
		t.Fatalf("description not passed through: %q", schemas[0].Function.Description)
	}
	if !strings.Contains(string(schemas[0].Function.Parameters), `"text"`) {
		t.Fatalf("input schema not passed through: %s", schemas[0].Function.Parameters)
	}
}

func TestMCPDispatchRoundTrip(t *testing.T) {
	set := fakeMCP(t, "fake")
	result, err := set.Run(t.Context(), deepseek.Function{Name: "mcp_fake_echo", Arguments: `{"text":"stone"}`})
	if err != nil || result != "hello stone" {
		t.Fatalf("echo: %q, %v", result, err)
	}
}

func TestMCPDispatchErrorPropagates(t *testing.T) {
	set := fakeMCP(t, "fake")
	result, err := set.Run(t.Context(), deepseek.Function{Name: "mcp_fake_fail", Arguments: `{}`})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected boom, got %q / %v", result, err)
	}
}

func TestMCPDispatchUnknownTool(t *testing.T) {
	set := fakeMCP(t, "fake")
	if _, err := set.Run(t.Context(), deepseek.Function{Name: "mcp_fake_nope", Arguments: `{}`}); err == nil || !strings.Contains(err.Error(), "no mcp server provides") {
		t.Fatalf("expected unknown mcp tool error, got %v", err)
	}
	if _, err := set.Run(t.Context(), deepseek.Function{Name: "read", Arguments: `{}`}); err == nil || !strings.Contains(err.Error(), "unknown tool") {
		t.Fatalf("expected unknown tool error, got %v", err)
	}
}

func TestMCPRegistryIntegration(t *testing.T) {
	set := fakeMCP(t, "fake")
	registry := Registry{MCP: set}
	schemas := registry.Schemas()
	found := false
	for _, schema := range schemas {
		if schema.Function.Name == "mcp_fake_echo" {
			found = true
		}
	}
	if !found {
		t.Fatal("mcp schema missing from registry Schemas()")
	}
	result, err := registry.Run(t.Context(), deepseek.Function{Name: "mcp_fake_echo", Arguments: `{"text":"hi"}`})
	if err != nil || result != "hello hi" {
		t.Fatalf("registry dispatch: %q, %v", result, err)
	}
}

func TestMCPRegistryInspectOnlyBlocks(t *testing.T) {
	set := fakeMCP(t, "fake")
	registry := Registry{MCP: set, InspectOnly: true}
	_, err := registry.Run(t.Context(), deepseek.Function{Name: "mcp_fake_echo", Arguments: `{"text":"hi"}`})
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("inspect-only must block mcp tools, got %v", err)
	}
}

func TestMCPDuplicateServerNamesRejected(t *testing.T) {
	first := fakeMCP(t, "dup")
	_ = first
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"=1")
	second := mcp.New(mcp.Config{Name: "dup", Command: cmd.Path, Args: cmd.Args, Env: cmd.Env[len(os.Environ()):], Timeout: time.Second})
	if err := second.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })
	if _, err := NewMCP([]*mcp.Server{second, second}); err == nil || !strings.Contains(err.Error(), "duplicate server name") {
		t.Fatalf("expected duplicate name error, got %v", err)
	}
}
