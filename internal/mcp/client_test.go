package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"gcoder/internal/mcptest"
)

const helperEnv = "GC_MCP_HELPER"

// TestMain switches this test binary into the fake MCP server when spawned
// by the tests below (exec.Command(os.Args[0]) with the helper flag).
func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "1" {
		if os.Getenv("GC_MCP_CHECK_ENV") == "1" {
			for _, name := range []string{"DEEPSEEK_API_KEY", "OPENAI_API_KEY"} {
				if _, present := os.LookupEnv(name); present {
					_, _ = os.Stderr.WriteString("unexpected inherited variable: " + name)
					os.Exit(1)
				}
			}
			if os.Getenv("PATH") != "test-path" || os.Getenv("GC_MCP_CONFIGURED") != "configured" {
				_, _ = os.Stderr.WriteString("missing PATH or explicitly configured variable")
				os.Exit(1)
			}
		}
		if os.Getenv("GC_MCP_NOISY") == "1" {
			_, _ = os.Stderr.WriteString("old diagnostic" + strings.Repeat("x", stderrTail*5) + "last diagnostic")
			os.Exit(1)
		}
		mcptest.Serve(os.Stdin, os.Stdout)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func startServer(t *testing.T, env ...string) *Server {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), append([]string{helperEnv + "=1"}, env...)...)
	server := New(Config{Name: "fake", Command: cmd.Path, Args: cmd.Args, Env: cmd.Env[len(os.Environ()):], Timeout: time.Second})
	if err := server.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server
}

func TestStartListsTools(t *testing.T) {
	server := startServer(t)
	tools := server.List()
	if len(tools) != 6 {
		t.Fatalf("expected 6 tools, got %d: %+v", len(tools), tools)
	}
	if tools[0].Name != "echo" || tools[0].Description == "" {
		t.Fatalf("unexpected first tool: %+v", tools[0])
	}
	if len(tools[0].InputSchema) == 0 {
		t.Fatal("echo should advertise an input schema")
	}
}

func TestCallText(t *testing.T) {
	server := startServer(t)
	result, err := server.Call(t.Context(), "echo", json.RawMessage(`{"text":"world"}`))
	if err != nil {
		t.Fatal(err)
	}
	if result != "hello world" {
		t.Fatalf("unexpected result %q", result)
	}
}

func TestCallErrorTool(t *testing.T) {
	server := startServer(t)
	result, err := server.Call(t.Context(), "fail", json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected boom error, got %v / %q", err, result)
	}
	if !strings.Contains(result, "boom") {
		t.Fatalf("isError result should still carry the tool text: %q", result)
	}
}

func TestCallImageAndStructured(t *testing.T) {
	server := startServer(t)
	image, err := server.Call(t.Context(), "image", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(image, "[image: image/png") {
		t.Fatalf("image: %q, %v", image, err)
	}
	structured, err := server.Call(t.Context(), "structured", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(structured, `"ok":true`) {
		t.Fatalf("structured: %q, %v", structured, err)
	}
}

func TestCallSkipsNotifications(t *testing.T) {
	server := startServer(t)
	result, err := server.Call(t.Context(), "notify", json.RawMessage(`{}`))
	if err != nil || result != "answered" {
		t.Fatalf("notify: %q, %v", result, err)
	}
}

func TestCallUnknownTool(t *testing.T) {
	server := startServer(t)
	_, err := server.Call(t.Context(), "nope", json.RawMessage(`{}`))
	if err == nil || !strings.Contains(err.Error(), "unknown tool") {
		t.Fatalf("expected unknown tool error, got %v", err)
	}
}

func TestCallInvalidArguments(t *testing.T) {
	server := startServer(t)
	if _, err := server.Call(t.Context(), "echo", json.RawMessage(`{`)); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestCallTimeoutKillsServer(t *testing.T) {
	server := startServer(t, "GC_MCP_SLOW=1")
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	_, err := server.Call(ctx, "slow", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected timeout")
	}
	if err := server.Close(); err != nil {
		t.Fatalf("Close after timeout: %v", err)
	}
}

func TestChildEnvironment(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "test-deepseek-secret")
	t.Setenv("OPENAI_API_KEY", "test-openai-secret")
	t.Setenv("PATH", "test-path")
	t.Setenv("GC_MCP_CONFIGURED", "parent")
	startServer(t, "GC_MCP_CHECK_ENV=1", "GC_MCP_CONFIGURED=configured")
}

func TestCallTimesOutIfChildStopsReading(t *testing.T) {
	server := startServer(t, "GC_MCP_STOP_READING=1")
	arguments := json.RawMessage(`{"text":"` + strings.Repeat("x", 2<<20) + `"}`)
	start := time.Now()
	_, err := server.Call(t.Context(), "echo", arguments)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "write:") {
		t.Fatalf("expected a write deadline error, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("stalled write took %s with a one-second timeout", elapsed)
	}
	if _, err := server.Call(t.Context(), "echo", json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "terminated") {
		t.Fatalf("expected subsequent calls to reject the terminated server, got %v", err)
	}
}

func TestStderrTailAndForwarding(t *testing.T) {
	var output bytes.Buffer
	server := New(Config{
		Command: os.Args[0], Env: []string{helperEnv + "=1", "GC_MCP_NOISY=1"},
		Timeout: time.Second, Stderr: &output,
	})
	err := server.Start(t.Context())
	if err == nil || !strings.HasSuffix(err.Error(), "last diagnostic") || strings.Contains(err.Error(), "old diagnostic") {
		t.Fatalf("expected only the recent diagnostics, got %v", err)
	}
	if server.stderr.size != stderrTail {
		t.Fatalf("retained %d stderr bytes, want %d", server.stderr.size, stderrTail)
	}
	want := "old diagnostic" + strings.Repeat("x", stderrTail*5) + "last diagnostic"
	if output.String() != want {
		t.Fatalf("forwarded %d stderr bytes, want all %d", output.Len(), len(want))
	}
}

func TestStartRejectsProtocolVersion(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"=1", "GC_MCP_BAD_VERSION=1")
	server := New(Config{Name: "old", Command: cmd.Path, Args: cmd.Args, Env: cmd.Env[len(os.Environ()):], Timeout: time.Second})
	err := server.Start(t.Context())
	if err == nil || !strings.Contains(err.Error(), "protocol version") {
		t.Fatalf("expected protocol version error, got %v", err)
	}
}

func TestStartMissingCommand(t *testing.T) {
	server := New(Config{Name: "empty"})
	if err := server.Start(t.Context()); err == nil {
		t.Fatal("expected error for empty command")
	}
}

func TestDoubleCloseIsSafe(t *testing.T) {
	server := startServer(t)
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	if err := server.Close(); err != nil {
		t.Fatalf("second Close should be a no-op: %v", err)
	}
}

func TestBoundCapsOutput(t *testing.T) {
	text := strings.Repeat("x", maxText+1000)
	got := bound(text)
	if len(got) != maxText || !strings.HasSuffix(got, "\n[mcp output truncated]") {
		t.Fatalf("bound length %d, want %d with truncation marker", len(got), maxText)
	}
	// Short text passes through untouched.
	if bound("short") != "short" {
		t.Fatal("short output must not be modified")
	}
}
