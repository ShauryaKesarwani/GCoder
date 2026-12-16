package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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

func TestChatFollowUp(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var body deepseek.Request
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		history := body.Messages
		answer := "first answer"
		switch len(history) {
		case 2:
			if history[1].Content != "first question" {
				t.Error("blank input should be skipped")
			}
		case 4:
			if history[2].Content != "first answer" || history[3].Content != "follow-up" {
				t.Error("missing previous answer or follow-up")
			}
			answer = "second answer"
		default:
			t.Error("unexpected history length", len(history))
		}
		fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":%q}}]}`, answer)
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
	conversation := agent.Run{
		Client: deepseek.New(server.URL, ""),
		Tools:  tools.Registry{Root: root},
		Log:    log, MaxTurns: 1, Effort: "auto", Progress: io.Discard,
	}
	input := strings.NewReader("\nfirst question\n/todos\n/session\nfollow-up\n")
	var output bytes.Buffer
	if err := chat(t.Context(), &conversation, input, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Agent> first answer") || !strings.Contains(output.String(), "Agent> second answer") {
		t.Fatal(output.String())
	}
	data, err := os.ReadFile(filepath.Join(log.Dir, "summary.json"))
	if !strings.Contains(output.String(), "#1 [completed] first question") || !strings.Contains(output.String(), log.Dir) {
		t.Fatal("missing local todo or session output")
	}
	var summary struct{ Turns, Prompts, TodosCompleted int }
	if err != nil || json.Unmarshal(data, &summary) != nil || summary.Turns != 2 || summary.Prompts != 2 || summary.TodosCompleted != 2 {
		t.Fatal("expected one summary covering both questions")
	}
}
