package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gcoder/internal/provider/deepseek"
)

func TestCompatibleEndpoint(t *testing.T) {
	// Match a real .env launch, including a /v1 prefix and an existing key name.
	dir := t.TempDir()
	t.Chdir(dir)
	for _, name := range []string{"MODEL_NAME", "MODEL_BASE_URL", "DEEPSEEK_API_KEY", "MODEL_API_KEY", "THINKING"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-credential" {
			t.Error("wrong endpoint or credentials")
		}
		var req deepseek.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req.Model != "vendor/coder" || req.Thinking.Type != "" || req.Effort != "" {
			t.Error("model overridden or unexpected reasoning settings")
		}
		switch len(req.Messages) {
		case 2:
			fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"type":"function","id":"t","function":{"name":"read","arguments":"{\"path\":\"example.txt\"}"}}]}}],"usage":{"prompt_tokens":100,"completion_tokens":10,"prompt_tokens_details":{"cached_tokens":20}}}`)
		case 4:
			if req.Messages[3].Content != "example" {
				t.Error("missing tool result")
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"verified"}}],"usage":{"prompt_tokens":200,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":100}}}`)
		default:
			t.Error("unexpected conversation")
		}
	}))
	defer s.Close()
	old := http.DefaultTransport
	http.DefaultTransport = s.Client().Transport
	defer func() { http.DefaultTransport = old }()
	env := "MODEL_BASE_URL=" + s.URL + "/v1/\nMODEL_NAME=vendor/coder\nDEEPSEEK_API_KEY=test-credential\n"
	if err := os.WriteFile(".env", []byte(env), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("example.txt", []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	var out, progress bytes.Buffer
	args := []string{"run", "--workspace", ".", "--allow-paid", "--state-dir", state, "--max-turns", "2", "--prompt", "read example.txt"}
	if err := run(t.Context(), args, nil, &out, &progress); err != nil {
		t.Fatal(err)
	}
	if out.String() != "verified\n" || !strings.Contains(progress.String(), "cache 40.00%") || !strings.Contains(progress.String(), "cost unknown") {
		t.Fatal(progress.String())
	}
	files, err := filepath.Glob(filepath.Join(state, "run-*", "usage.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing usage log")
	}
	data, err := os.ReadFile(files[0])
	if err != nil || bytes.Count(data, []byte(`"model":"vendor/coder"`)) != 2 || bytes.Contains(data, []byte("price_nano_usd_per_token")) {
		t.Fatal("custom usage mislabeled")
	}
}

func TestHeadless(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "mock-credential")
	t.Setenv("MODEL_NAME", "deepseek-flash")
	state, workspace := t.TempDir(), t.TempDir()
	var first deepseek.Request
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req deepseek.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if r.Header.Get("Authorization") != "" || req.Effort != "high" || req.Model != "deepseek-flash" || len(req.Tools) != 3 {
			t.Error("unexpected config or leaked key")
		}
		switch len(req.Messages) {
		case 2:
			first = req
			fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{
			"role":"assistant","content":null,"reasoning_content":"private fixture","tool_calls":[
			{"type":"function","id":"1","function":{"name":"write","arguments":"{\"path\":\"a\",\"content\":\"abc\"}"}},
			{"type":"function","id":"2","function":{"name":"edit","arguments":"{\"path\":\"a\",\"oldText\":\"a\",\"newText\":\"d\"}"}},
			{"type":"function","id":"3","function":{"name":"read","arguments":"{\"path\":\"../escape\"}"}},
			{"type":"function","id":"4","function":{"name":"read","arguments":"{\"path\":\"a\"}"}}
			]}}],"usage":{"prompt_tokens":100,"completion_tokens":30,"prompt_cache_hit_tokens":0,"prompt_cache_miss_tokens":100}}`)
		case 7:
			m := req.Messages
			if !reflect.DeepEqual(first.Messages, m[:2]) || !reflect.DeepEqual(first.Tools, req.Tools) {
				t.Error("changed prefix")
			}
			if m[2].Reasoning == nil || *m[2].Reasoning != "private fixture" || len(m[2].Calls) != 4 {
				t.Error("lost assistant state")
			}
			for i, msg := range m[3:] {
				if msg.Role != "tool" || msg.CallID != fmt.Sprint(i+1) {
					t.Error("wrong order")
				}
			}
			if !strings.HasPrefix(m[5].Content, "error:") || m[6].Content != "dbc" {
				t.Error("wrong results")
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"done"}}],"usage":{"prompt_tokens":300,"completion_tokens":10,"prompt_cache_hit_tokens":200,"prompt_cache_miss_tokens":100}}`)
		default:
			t.Errorf("unexpected history length %d", len(req.Messages))
		}
	}))
	defer s.Close()
	var out, progress bytes.Buffer
	args := []string{"run", "--workspace", workspace, "--base-url", s.URL, "--state-dir", state, "--max-turns", "2", "--budget-usd", "5", "--thinking", "high"}
	if err := run(t.Context(), args, strings.NewReader("test mock-credential"), &out, &progress); err != nil {
		t.Fatal(err)
	}
	if out.String() != "done\n" || strings.Contains(progress.String(), "private fixture") || !strings.Contains(progress.String(), "cache 50.00%") {
		t.Fatal("unexpected rendering")
	}
	files, err := filepath.Glob(filepath.Join(state, "mock", "run-*", "*.json*"))
	if err != nil || len(files) != 3 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		body, err := os.ReadFile(file)
		if err != nil || bytes.Contains(body, []byte("private fixture")) || bytes.Contains(body, []byte("mock-credential")) {
			t.Fatalf("unsafe or missing log: %s", file)
		}
		if filepath.Base(file) == "summary.json" && !bytes.Contains(body, []byte(`"CacheRate":0.5`)) {
			t.Fatal(string(body))
		}
	}
}
