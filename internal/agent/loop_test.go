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
