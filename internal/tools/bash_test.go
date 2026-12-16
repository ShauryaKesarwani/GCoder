//go:build linux || darwin

package tools

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gcoder/internal/process"
	"gcoder/internal/provider/deepseek"
)

func TestBashFailure(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	output, fail := process.Detect().Run(t.Context(), root.Name(), "(echo diagnostics; exit 101) 2>&1 | tail -30", 5*time.Second, nil, nil)
	if fail == nil || !strings.Contains(fail.Error(), "101") || output != "diagnostics\n" {
		t.Fatalf("pipeline: %q %v", output, fail)
	}
	registry := Registry{Root: root, Shell: process.Detect(), Timeout: 5 * time.Second, AllowedCommands: []string{"echo diagnostics >&2; exit 3"}}
	result, err := registry.bash(t.Context(), `{"command":"echo diagnostics >&2; exit 3"}`)
	if err == nil || !strings.Contains(err.Error(), "exit status 3") || result != "diagnostics\n" {
		t.Fatalf("%q %v", result, err)
	}
	for _, args := range []string{`{"command":"pwd","timeout":6}`, `{"command":"pwd","timeout":0}`, `{"command":"pwd","operation":"invalid"}`, `{"command":"pwd","env":{}}`} {
		if _, err := registry.bash(t.Context(), args); err == nil {
			t.Error(args)
		}
	}
}

func TestBackgroundCommands(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	registry := Registry{Root: root, Shell: process.Detect(), Timeout: 10 * time.Second, Jobs: &process.Jobs{}}
	defer registry.Jobs.StopAll()
	ctx := t.Context()
	start := `{"operation":"start","command":"sleep 30"}`
	if _, err := registry.bash(ctx, start); err == nil || !strings.Contains(err.Error(), "requires approval") {
		t.Fatalf("headless approval: %v", err)
	}
	registry.AllowedCommands = []string{"sleep 30", "cat ../file"}
	for _, args := range []string{
		`{"operation":"start","command":"cat ../file"}`,
		`{"operation":"start","command":"sleep 30","timeout":11}`,
		`{"operation":"start","command":"sleep 30","timeout":-1}`,
		`{"operation":"status","process_id":"job-1","command":"pwd"}`,
		`{"operation":"stop","process_id":"job-1","timeout":1}`,
		`{"operation":"stop","process_id":"1234"}`,
	} {
		if _, err := registry.bash(ctx, args); err == nil {
			t.Error(args)
		}
	}
	for _, step := range []struct{ args, want string }{
		{`{"operation":"run","process_id":"job-1","command":"pwd"}`, "exit status 0"},
		{`{"operation":"start","process_id":"job-99","command":"sleep 30"}`, "process_id=job-1: started"},
		{`{"operation":"list"}`, "job-1: running | sleep 30"},
		{`{"operation":"status","process_id":"job-1"}`, "running"},
		{`{"operation":"stop","process_id":"job-1"}`, "stopped"},
		{`{"operation":"status","process_id":"job-1"}`, "stopped"},
	} {
		result, err := registry.bash(ctx, step.args)
		if err != nil || !strings.Contains(result, step.want) {
			t.Fatalf("%s: %q %v", step.args, result, err)
		}
	}
}

func TestWaitForLocalHTTP(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ready" {
			t.Error("followed redirect")
		}
		if calls.Add(1) == 1 {
			http.Redirect(w, r, "/wrong", 302)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	r := Registry{Jobs: &process.Jobs{}, Timeout: 5 * time.Second, Shell: process.Detect()}
	defer r.Jobs.StopAll()
	id, err := r.Jobs.Start(t.Context(), r.Shell, t.TempDir(), "sleep 10", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := 204
	args := bashArguments{ProcessID: id, URL: server.URL + "/ready", ExpectedStatus: &want}
	if got, err := r.waitHTTP(t.Context(), args); err != nil || !strings.Contains(got, "204") || calls.Load() != 2 {
		t.Fatal(got, err)
	}
	for _, u := range []string{"http://example.org:80", "http://localhost@remote:8080", "http://127.0.0.1", "https://localhost:5150"} {
		bad := args
		bad.URL = u
		if _, err := r.waitHTTP(t.Context(), bad); err == nil {
			t.Error(u)
		}
	}
	r.StrictShell = true
	if _, err := r.waitHTTP(t.Context(), args); err == nil {
		t.Error("strict wait")
	}
	r.StrictShell = false
	r.Jobs.Stop(id)
	if got, err := r.waitHTTP(t.Context(), args); err == nil || !strings.Contains(got, "stopped") || calls.Load() != 2 {
		t.Fatal(got, err)
	}
}

func TestInspectionAndApprovals(t *testing.T) {
	r := Registry{Shell: process.Detect(), InspectOnly: true, Approvals: &ApprovalStats{}}
	for _, fn := range []deepseek.Function{
		{Name: "write", Arguments: `{"path":"x","content":"x"}`},
		{Name: "edit", Arguments: `{"path":"x","oldText":"x","newText":"y"}`},
		{Name: "bash", Arguments: `{"command":"cargo test"}`},
		{Name: "bash", Arguments: `{"operation":"stop","process_id":"job-1"}`},
	} {
		if _, err := r.Run(t.Context(), fn); err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Fatal(fn, err)
		}
	}
	for _, cmd := range []string{"cargo test", "cargo install loco", "powershell -Command \"Stop-Process -Id 123\""} {
		r.authorize(t.Context(), bashArguments{Command: cmd})
	}
	if *r.Approvals != (ApprovalStats{Automatic: 1, HeadlessRefused: 1, Blocked: 1}) {
		t.Fatal(r.Approvals)
	}
}
