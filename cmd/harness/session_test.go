package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gcoder/internal/agent"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

// A final tool batch uses the last call. A follow-up must still see its
// results, with fresh call capacity but the original instructions and plan.
func TestFollowUpAfterLimit(t *testing.T) {
	project := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	root, err := os.OpenRoot(project)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for name, text := range map[string]string{"agents.md": "Check the guide first", "skills.md": "Use short examples", "sample.go": "package sample"} {
		if err := root.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request deepseek.Request
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		m := request.Messages
		if !strings.Contains(m[0].Content, "Check the guide first") || strings.Contains(m[0].Content, "Use short examples") {
			t.Error("instructions changed or skill body loaded too early")
		}
		if len(m) == 2 {
			if err := root.WriteFile("agents.md", []byte("new instructions"), 0600); err != nil {
				t.Error(err)
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[
			{"id":"g","type":"function","function":{"name":"grep","arguments":"{\"pattern\":\"package\",\"glob\":\"*.go\"}"}},
			{"id":"s","type":"function","function":{"name":"load_skill","arguments":"{\"name\":\"skills\"}"}},
			{"id":"t","type":"function","function":{"name":"todo","arguments":"{\"items\":[{\"text\":\"Verify result\",\"status\":\"pending\"}]}"}}
			]}}]}`)
			return
		}
		if len(m) != 7 || m[3].Content != "sample.go:1: package sample" || m[4].Content != "Use short examples" || !strings.Contains(m[5].Content, "#2 [pending] Verify result") || m[6].Content != "continue" {
			t.Error("missing tool batch or follow-up")
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"received"}}]}`)
	}))
	defer server.Close()
	var output bytes.Buffer
	run := agent.Run{Client: deepseek.New(server.URL, ""), Log: log, Tools: tools.Registry{Root: root}, MaxTurns: 1, Effort: "auto", Progress: &output}
	if err := chat(t.Context(), &run, strings.NewReader("inspect\n/skills\ncontinue\n/todos\n/exit\n"), &output); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Call limit reached", "Agent> received", "skills (project)", "#2 [pending] Verify result", "#3 [completed] continue"} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("missing %q: %s", want, output.String())
		}
	}
	transcript, err := os.ReadFile(filepath.Join(log.Dir, "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(transcript), []byte("\n"))
	roles := []string{"system", "user", "assistant", "tool", "tool", "tool", "user", "assistant"}
	if len(lines) != len(roles) {
		t.Fatalf("got %d transcript entries", len(lines))
	}
	for i, line := range lines {
		var msg deepseek.Message
		if json.Unmarshal(line, &msg) != nil || msg.Role != roles[i] {
			t.Fatalf("bad history entry %d", i)
		}
	}
}

func TestSmallContextIsShared(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req deepseek.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if len(req.Messages) != 2 || req.MaxTokens < 256 || req.MaxTokens >= 8192 {
			t.Errorf("unexpected request: %d messages, max_tokens=%d", len(req.Messages), req.MaxTokens)
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":8100,"completion_tokens":5}}`)
	}))
	defer server.Close()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	conversation := agent.Run{Client: deepseek.New(server.URL, ""), Log: log, Tools: tools.Registry{Root: root}, ContextLimit: 8192, MaxTurns: 1, Effort: "auto", Progress: &output}
	err = chat(t.Context(), &conversation, strings.NewReader("hello\nsecond question\n"), &output)
	if err == nil || !strings.Contains(err.Error(), "context limit") || !strings.Contains(output.String(), "Agent> ok") {
		t.Fatalf("expected one answer and a context stop, got %v: %s", err, output.String())
	}
}
