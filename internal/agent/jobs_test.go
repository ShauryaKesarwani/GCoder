//go:build linux || darwin

package agent

import (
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
