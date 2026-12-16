package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

func TestInterruptedBatchAndRecovery(t *testing.T) {
	state := t.TempDir()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	start := func() *Run {
		log, err := session.New(state)
		if err != nil {
			t.Fatal(err)
		}
		r := &Run{Effort: "auto", Decisions: "ask", Progress: io.Discard, Log: log, Tools: tools.Registry{Root: root}}
		if err := r.Start(); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := start()
	r.stats.Prompts = 1
	if err := r.appendMessage(deepseek.Message{Role: "user", Content: "check compiler"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r.Tools.Ask = func(context.Context, tools.Question) (string, error) { cancel(); return "", context.Canceled }
	calls := []deepseek.Call{
		{ID: "q", Function: deepseek.Function{Name: "question", Arguments: `{"prompt":"Next step?","options":["verify","defer"],"recommended":1}`}},
		{ID: "w", Function: deepseek.Function{Name: "write", Arguments: `{"path":"should-not-exist","content":"no"}`}},
	}
	if err := r.appendMessage(deepseek.Message{Role: "assistant", Calls: calls}); err != nil {
		t.Fatal(err)
	}
	if err := r.executeTools(ctx, calls); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	m := r.request.Messages
	if len(m) != 5 || m[3].CallID != "q" || m[4].CallID != "w" {
		t.Fatal("incomplete tool batch")
	}
	if _, err := root.Stat("should-not-exist"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("ran skipped tool")
	}
	if err := r.Finish(nil); err != nil {
		t.Fatal(err)
	}
	next := start()
	defer next.Finish(nil)
	got := next.Resume()
	if !strings.Contains(got, "check compiler") || len(next.request.Messages) != 2 || len(next.request.Messages[1].Calls) != 0 || next.stats.Prompts != 0 {
		t.Fatal(got)
	}
	if strings.Contains(next.Resume(), "Recovered") {
		t.Fatal("imported twice")
	}
}
