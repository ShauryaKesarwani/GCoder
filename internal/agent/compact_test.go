package agent

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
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
		raw, err := run.requestBody(t.Context())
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
		again, err := run.requestBody(t.Context())
		if err != nil || string(raw) != string(again) {
			t.Fatal("checkpoint did not stabilize")
		}
		batch("bulk", strings.Repeat("z", 10000))
		batch("new", "real result")
	}
}

func TestArchivedEvidenceSurvivesCompaction(t *testing.T) {
	log, err := session.New(t.TempDir(), "private-value")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	text := strings.Repeat("a", 20000) + "MIDDLE private-value" + strings.Repeat("z", 20000)
	if err := root.WriteFile("report", []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	run := Run{Log: log, Progress: io.Discard, Effort: "auto", Tools: tools.Registry{Root: root}}
	if err := run.Start(); err != nil {
		t.Fatal(err)
	}
	defer run.Finish(nil)
	call := deepseek.Call{ID: "read", Type: "function", Function: deepseek.Function{Name: "read", Arguments: `{"path":"report"}`}}
	run.request.Messages = append(run.request.Messages, deepseek.Message{Role: "user", Content: "first"}, deepseek.Message{Role: "assistant", Calls: []deepseek.Call{call}})
	if err := run.executeTools(t.Context(), []deepseek.Call{call}); err != nil {
		t.Fatal(err)
	}
	preview := run.request.Messages[3].Content
	if len(preview) > 4096 || !strings.Contains(preview, "read_output id=1") {
		t.Fatal("missing pointer")
	}
	run.request.Messages = append(run.request.Messages, deepseek.Message{Role: "assistant", Content: "done"}, deepseek.Message{Role: "user", Content: "follow up"})
	run.usedTokens = run.ContextLimit
	raw, err := run.requestBody(t.Context())
	if err != nil || strings.Contains(string(raw), "aaaaaaaaaa") || !strings.Contains(run.request.Messages[1].Content, "read_output id=1") {
		t.Fatal("lost reference or replayed stale result", err)
	}
	if err := root.Remove("report"); err != nil {
		t.Fatal(err)
	}
	result, err := run.Tools.Run(t.Context(), deepseek.Function{Name: "read_output", Arguments: `{"id":1,"search":"MIDDLE"}`})
	if err != nil || !strings.Contains(result, "MIDDLE [redacted]") || strings.Contains(result, "private-value") {
		t.Fatal("missing or unsanitized evidence", err)
	}
}

func TestMixedDecisionAndActiveBatches(t *testing.T) {
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := Run{Log: log, Progress: io.Discard, ContextLimit: 20000, Tools: tools.Registry{Outputs: &tools.Outputs{Dir: log.Dir}}}
	defer run.Tools.Outputs.Close()
	call := func(id, name string) deepseek.Call {
		return deepseek.Call{ID: id, Function: deepseek.Function{Name: name}}
	}
	run.request.Messages = []deepseek.Message{
		{Role: "system", Content: "fixed"},
		{Role: "user", Content: "earlier"},
		{Role: "assistant", Calls: []deepseek.Call{call("q", "question"), call("r", "read")}},
		{Role: "tool", CallID: "q", Content: "use SQLite"},
		{Role: "tool", CallID: "r", Content: strings.Repeat("old", 1100)},
		{Role: "user", Content: "active"},
		{Role: "assistant", Calls: []deepseek.Call{call("a", "find")}},
		{Role: "tool", CallID: "a", Content: "file.rs"},
		{Role: "assistant", Calls: []deepseek.Call{call("b", "stat")}},
		{Role: "tool", CallID: "b", Content: "7 bytes"},
	}
	run.usedTokens = 19000
	if _, err := run.requestBody(t.Context()); err != nil {
		t.Fatal(err)
	}
	m := run.request.Messages
	if len(m) != 11 || m[4].Content != "use SQLite" || m[5].CallID != "r" || !strings.Contains(m[5].Content, "read_output id=1") || strings.Contains(m[5].Content, "oldold") || m[8].Content != "file.rs" || m[10].Content != "7 bytes" {
		t.Fatal("lost decision, stale sibling, or missing active tool result")
	}
}
