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

	"gcoder/internal/agent"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

func TestQuestionAndFollowUp(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req deepseek.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req.Tools[len(req.Tools)-1].Function.Name != "question" {
			t.Error("missing question")
		}
		switch len(req.Messages) {
		case 2:
			fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"q","type":"function","function":{"name":"question","arguments":"{\"prompt\":\"Storage?\",\"options\":[\"SQLite\",\"Memory\"],\"recommended\":1}"}}]}}]}`)
			return
		case 4:
			if req.Messages[3].CallID != "q" || req.Messages[3].Content != "Memory" {
				t.Error("answer lost")
			}
		case 6:
			if req.Messages[5].Content != "continue" {
				t.Error("follow-up lost")
			}
		default:
			t.Error("unexpected request")
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"done"}}]}`)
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
	var out bytes.Buffer
	run := agent.Run{Log: log, Client: deepseek.New(server.URL, ""), Tools: tools.Registry{Root: root}, Effort: "auto", MaxTurns: 3, Decisions: "ask", Progress: &out}
	if err := plainChat(t.Context(), &run, strings.NewReader("build\n9\n2\ncontinue\n/exit\n"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), tools.Delegate) || strings.Count(out.String(), "Agent> done") != 2 {
		t.Fatal(out.String())
	}
}
