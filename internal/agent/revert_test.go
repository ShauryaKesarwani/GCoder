package agent

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

type revertClient struct{}

func (revertClient) Complete(context.Context, []byte) (deepseek.Response, []byte, error) {
	return deepseek.Response{Choices: []deepseek.Choice{{Finish: "stop", Message: deepseek.Message{Role: "assistant", Content: strings.Repeat("result ", 400)}}}}, []byte(`{}`), nil
}

func TestRevertAcrossCompaction(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := Run{EnableRevert: true, Client: revertClient{}, MaxTurns: 1, Effort: "auto", Log: log, Progress: io.Discard, Tools: tools.Registry{Root: root}}
	if err := run.Start(); err != nil {
		t.Fatal(err)
	}
	defer run.Finish(nil)
	for _, prompt := range []string{"keep this", "first removed", "second removed"} {
		if _, err := run.Ask(t.Context(), prompt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := run.Compact(t.Context(), ""); err != nil || !run.hasCheckpoint {
		t.Fatal("expected checkpoint", err)
	}
	if _, _, err := run.Revert(4); err == nil {
		t.Fatal("accepted excessive count")
	}
	prompt, _, err := run.Revert(2)
	if err != nil || prompt != "first removed" || run.stats.Calls != 3 || run.hasCheckpoint || len(run.request.Messages) != 3 || run.Tools.Todos.Snapshot().Total != 1 {
		t.Fatal("incorrect turn restoration", prompt, err)
	}
	if _, err := run.Ask(t.Context(), "replacement"); err != nil {
		t.Fatal(err)
	}
	handoff, err := readHandoff(log.Dir, 65536)
	if err != nil || strings.Contains(handoff, "removed") || !strings.Contains(handoff, "replacement") || !strings.Contains(handoff, "keep this") {
		t.Fatal("resume resurrected reverted turns", err)
	}
}
