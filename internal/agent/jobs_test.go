//go:build linux || darwin

package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gcoder/internal/metrics"
	"gcoder/internal/process"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

func TestExplanationAfterCompactionLeavesServerAlone(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req deepseek.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		last := req.Messages[len(req.Messages)-1]
		if last.Role == "user" {
			if !strings.Contains(req.Messages[1].Content, "job-1: running") || last.Content != "Explain the project architecture." {
				t.Error("lost job or request")
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[
				{"type":"function","id":"stop","function":{"name":"bash","arguments":"{\"operation\":\"stop\",\"process_id\":\"job-1\"}"}}
			]}}]}`)
			return
		}
		if !strings.Contains(last.Content, "read-only") {
			t.Error(last.Content)
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Architecture"}}]}`)
	}))
	defer model.Close()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := Run{Log: log, MaxTurns: 2, Effort: "auto", Progress: io.Discard, Tools: tools.Registry{Root: root, Shell: process.Detect()}}
	if err := run.Start(); err != nil {
		t.Fatal(err)
	}
	defer run.Finish(nil)
	if _, err := run.Tools.Jobs.Start(t.Context(), run.Tools.Shell, root.Name(), "sleep 30", 0, nil); err != nil {
		t.Fatal(err)
	}
	run.request.Messages = append(run.request.Messages, deepseek.Message{Role: "user", Content: "Build and verify"}, deepseek.Message{Role: "assistant", Content: strings.Repeat("old verification ", 600)})
	if _, err := run.Compact(t.Context(), ""); err != nil || run.stats.Compactions != 1 {
		t.Fatal("compact", err)
	}
	run.Client = deepseek.New(model.URL, "")
	answer, err := run.Ask(t.Context(), "Explain the project architecture.")
	if err != nil || answer != "Architecture" || !strings.Contains(run.Tools.Jobs.List(), "job-1: running") {
		t.Fatal(answer, err, run.Tools.Jobs.List())
	}
}

// The model never requests stop. Finish must still clean up on every exit path.
func TestSessionCleansUpJobs(t *testing.T) {
	for _, test := range []struct {
		name          string
		maxTurns      int
		expectedError string
	}{
		{"normal", 2, ""},
		{"provider failure", 2, "HTTP 503"},
		{"turn limit", 1, "turn limit"},
		{"budget limit", 2, "budget ceiling"},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(body), "process_id=job-1: started") {
					fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[
						{"type":"function","id":"start","function":{"name":"bash","arguments":"{\"operation\":\"start\",\"command\":\"sleep 30\",\"timeout\":0}"}}
					]}}],"usage":{"prompt_tokens":2000,"completion_tokens":30}}`)
					return
				}
				if test.name == "provider failure" {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"finished"}}]}`)
			}))
			defer model.Close()
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			log, err := session.New(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			run := Run{
				Client: deepseek.New(model.URL, ""), Log: log, MaxTurns: test.maxTurns, Effort: "auto", Progress: io.Discard,
				Tools: tools.Registry{Root: root, Shell: process.Detect(), Timeout: 10 * time.Second, AllowedCommands: []string{"sleep 30"}},
			}
			if test.name == "budget limit" {
				// Enough for one full reservation, but not another after the first charge.
				run.Budget, err = metrics.Open(t.TempDir(), 323_000_000)
				if err != nil {
					t.Fatal(err)
				}
				defer run.Budget.Close()
			}
			_, err = run.Execute(t.Context(), "start a long-running job")
			if test.expectedError == "" && err != nil || test.expectedError != "" && (err == nil || !strings.Contains(err.Error(), test.expectedError)) {
				t.Fatalf("unexpected termination: %v", err)
			}
			status, err := run.Tools.Jobs.Status("job-1")
			if err != nil || !strings.Contains(status, "stopped") {
				t.Fatalf("session left job: %q %v", status, err)
			}
		})
	}
}
