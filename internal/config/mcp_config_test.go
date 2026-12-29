package config

import (
	"os"
	"reflect"
	"testing"
	"time"
)

func TestMCPConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("MODEL_NAME", "deepseek-flash")
	t.Setenv("THINKING", "auto")
	t.Setenv("STATE_DIR", t.TempDir())
	t.Setenv("MCP_SERVERS", "")
	if err := os.Unsetenv("MCP_SERVERS"); err != nil {
		t.Fatal(err)
	}
	args := []string{"run", "--base-url", "http://127.0.0.1:8080", "--prompt", "task"}

	// Repeated --mcp NAME=COMMAND [ARGS...] flags.
	cfg, err := Parse(append(args,
		"--mcp", "pw=npx @playwright/mcp@latest",
		"--mcp", "other=echo hi there",
		"--mcp-timeout", "90s"), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []MCPServer{
		{Name: "pw", Command: "npx", Args: []string{"@playwright/mcp@latest"}},
		{Name: "other", Command: "echo", Args: []string{"hi", "there"}},
	}
	if !reflect.DeepEqual(cfg.MCPServers, want) {
		t.Fatalf("flag servers:\n got %+v\nwant %+v", cfg.MCPServers, want)
	}
	if cfg.MCPTimeout != 90*time.Second {
		t.Fatalf("mcp timeout %v", cfg.MCPTimeout)
	}

	// MCP_SERVERS as a JSON object of "command args" strings.
	t.Setenv("MCP_SERVERS", `{"pw":"npx -y @playwright/mcp@latest"}`)
	cfg, err = Parse(args, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.MCPServers) != 1 || cfg.MCPServers[0].Name != "pw" ||
		cfg.MCPServers[0].Command != "npx" ||
		!reflect.DeepEqual(cfg.MCPServers[0].Args, []string{"-y", "@playwright/mcp@latest"}) {
		t.Fatalf("env object servers: %+v", cfg.MCPServers)
	}

	// MCP_SERVERS as a JSON object with detailed server objects.
	t.Setenv("MCP_SERVERS", `{"pw":{"command":"npx","args":["-y","@playwright/mcp@latest"],"env":["FOO=1"]}}`)
	cfg, err = Parse(args, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.MCPServers) != 1 || cfg.MCPServers[0].Command != "npx" ||
		!reflect.DeepEqual(cfg.MCPServers[0].Env, []string{"FOO=1"}) {
		t.Fatalf("env detailed servers: %+v", cfg.MCPServers)
	}

	// MCP_SERVERS as a JSON array.
	t.Setenv("MCP_SERVERS", `[{"name":"a","command":"one","args":["x"]},{"name":"b","command":"two"}]`)
	cfg, err = Parse(args, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.MCPServers) != 2 || cfg.MCPServers[0].Name != "a" || cfg.MCPServers[1].Name != "b" {
		t.Fatalf("env array servers: %+v", cfg.MCPServers)
	}

	// MCP_SERVERS as a plain NAME=COMMAND value.
	t.Setenv("MCP_SERVERS", "pw=npx @playwright/mcp@latest")
	cfg, err = Parse(args, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.MCPServers) != 1 || cfg.MCPServers[0].Command != "npx" {
		t.Fatalf("plain env server: %+v", cfg.MCPServers)
	}

	// Explicit flags win over the environment.
	t.Setenv("MCP_SERVERS", "envonly=echo")
	cfg, err = Parse(append(args, "--mcp", "flagonly=echo"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.MCPServers) != 1 || cfg.MCPServers[0].Name != "flagonly" {
		t.Fatalf("flag should win over env: %+v", cfg.MCPServers)
	}
}

func TestMCPConfigRejectsBadValues(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("MODEL_NAME", "deepseek-flash")
	t.Setenv("THINKING", "auto")
	t.Setenv("STATE_DIR", t.TempDir())
	args := []string{"run", "--base-url", "http://127.0.0.1:8080", "--prompt", "task"}
	if _, err := Parse(append(args, "--mcp", "nodash"), nil); err == nil {
		t.Fatal("expected error for missing = in --mcp")
	}
	if _, err := Parse(append(args, "--mcp", "=onlyargs"), nil); err == nil {
		t.Fatal("expected error for empty name")
	}
	if _, err := Parse(append(args, "--mcp-timeout", "500ms"), nil); err == nil {
		t.Fatal("expected error for tiny mcp-timeout")
	}
	t.Setenv("MCP_SERVERS", `{"pw":{}}`)
	if _, err := Parse(args, nil); err == nil {
		t.Fatal("expected error for server without command")
	}
	t.Setenv("MCP_SERVERS", `[{"name":"a"}]`)
	if _, err := Parse(args, nil); err == nil {
		t.Fatal("expected error for server without command in array")
	}
}
