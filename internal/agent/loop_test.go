package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gcoder/internal/metrics"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

func TestSetupQuestionUsesChoices(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case bytes.Contains(body, []byte(`"tool_call_id":"choice"`)):
			if !bytes.Contains(body, []byte(`"content":"Defer"`)) {
				t.Error("lost user choice")
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Deferred."}}]}`)
		case bytes.Contains(body, []byte("GCoder reminder")):
			fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"type":"function","id":"choice","function":{"name":"question","arguments":"{\"prompt\":\"How to proceed?\",\"options\":[\"Verify\",\"Defer\"],\"recommended\":1}"}}]}}]}`)
		default:
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Shall I install any of these (and if so, which)? I'll wait."}}]}`)
		}
	}))
	defer server.Close()
	asked := false
	run := Run{Decisions: "ask", Effort: "auto", MaxTurns: 3, Log: log, Progress: io.Discard, Client: deepseek.New(server.URL, ""), Tools: tools.Registry{Root: root, Ask: func(_ context.Context, q tools.Question) (string, error) {
		asked = true
		return q.Options[1], nil
	}}}
	answer, err := run.Execute(t.Context(), "Inspect only")
	if err != nil || !asked || answer != "Deferred." || run.stats.Prompts != 1 {
		t.Fatal(answer, err)
	}
}

func TestLimits(t *testing.T) {
	for _, tc := range []struct {
		name         string
		turns, calls int
		prompt       string
	}{
		{"turn limit", 2, 2, "test"},
		{"repetition limit", 8, 5, "test"},
		{"context limit", 1, 0, strings.Repeat("x", metrics.Context)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if bytes.Count(body, []byte("tool_call_id")) >= 3 && !bytes.Contains(body, []byte("Change approach")) {
					t.Error("missing warning")
				}
				fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"type":"function","id":"a","function":{"name":"read","arguments":"{\"path\":\"absent\"}"}}]}}],"usage":{"prompt_tokens":12,"completion_tokens":2}}`)
			}))
			defer s.Close()
			state := t.TempDir()
			l, err := metrics.Open(state, metrics.Dollar)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			log, err := session.New(state)
			if err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			run := Run{Client: deepseek.New(s.URL, ""), Tools: tools.Registry{Root: root}, Log: log, Budget: l, MaxTurns: tc.turns, Effort: "high", Progress: io.Discard}
			_, err = run.Execute(context.Background(), tc.prompt)
			if err == nil || !strings.Contains(err.Error(), tc.name) || run.stats.Calls != tc.calls {
				t.Fatalf("%v: %+v", err, run.stats)
			}
			if _, err := os.Stat(filepath.Join(log.Dir, "summary.json")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
