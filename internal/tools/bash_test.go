//go:build linux || darwin

package tools

import (
	"os"
	"strings"
	"testing"
	"time"

	"gcoder/internal/process"
)

func TestBashFailure(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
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
