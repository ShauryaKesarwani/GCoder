package agent

import (
	"encoding/json"
	"io"
	"strings"
	"testing"

	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
)

func TestCompactPreservesDecisionsAndWholeBatches(t *testing.T) {
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := Run{Log: log, Progress: io.Discard, ContextLimit: 12000}
	run.request = deepseek.Request{MaxTokens: 8192, Messages: []deepseek.Message{
		{Role: "system", Content: "stable"},
		{Role: "user", Content: "original task"},
		{Role: "assistant", Calls: []deepseek.Call{{ID: "choice", Function: deepseek.Function{Name: "question"}}}},
		{Role: "tool", CallID: "choice", Content: "SQLite"},
	}}
	batch := func(id, text string) {
		run.request.Messages = append(run.request.Messages,
			deepseek.Message{Role: "assistant", Calls: []deepseek.Call{{ID: id, Function: deepseek.Function{Name: "read", Arguments: `{"path":"notes.rs"}`}}}},
			deepseek.Message{Role: "tool", CallID: id, Content: text})
	}
	batch("old", strings.Repeat("x", 10000))
	batch("latest", "real result")
	for i := 1; i <= 2; i++ {
		raw, err := run.requestBody()
		if err != nil {
			t.Fatal(err)
		}
		var req deepseek.Request
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatal(err)
		}
		m := req.Messages
		if run.stats.Compactions != i || len(m) != 7 || m[0].Content != "stable" || !strings.Contains(m[1].Content, "notes.rs") || m[2].Content != "original task" || m[3].Calls[0].ID != m[4].CallID || m[4].Content != "SQLite" || m[5].Calls[0].ID != m[6].CallID || m[6].Content != "real result" {
			t.Fatal("lost context or split a batch")
		}
		again, err := run.requestBody()
		if err != nil || string(raw) != string(again) {
			t.Fatal("checkpoint did not stabilize")
		}
		batch("bulk", strings.Repeat("z", 10000))
		batch("new", "real result")
	}
}
