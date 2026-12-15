//go:build linux || darwin

package process

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBash(t *testing.T) {
	shell := Detect()
	if shell.Name != "Bash" {
		t.Fatal("Bash not detected")
	}
	t.Setenv("DEEPSEEK_API_KEY", "hidden")
	t.Setenv("BASH_ENV", "should-not-be-loaded")
	dir := t.TempDir()
	var live strings.Builder
	output, err := shell.Run(t.Context(), dir, `printf '%s\n' "$PWD" "${DEEPSEEK_API_KEY:-absent}" "${BASH_ENV:-absent}"; echo problem >&2; exit 7`, 5*time.Second, nil, func(s string) { live.WriteString(s) })
	if err == nil || err.Error() != "exit status 7" || !strings.Contains(output, "absent\nabsent\nproblem") || !strings.HasPrefix(output, dir+"\n") || live.String() != output {
		t.Fatalf("%q %v", output, err)
	}
}

func TestTimeoutKillsChild(t *testing.T) {
	dir := t.TempDir()
	output, err := Detect().Run(t.Context(), dir, `(sleep 0.6; touch leaked) & echo ready; wait`, 300*time.Millisecond, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "timed out") || output != "ready\n" {
		t.Fatalf("%q %v", output, err)
	}
	time.Sleep(500 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "leaked")); !os.IsNotExist(err) {
		t.Fatal("child escaped timeout")
	}
}

func TestCancelWhileRunning(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	output, err := Detect().Run(ctx, t.TempDir(), `echo ready; sleep 20`, 3*time.Second, nil, func(string) { cancel() })
	if !errors.Is(err, context.Canceled) || output != "ready\n" {
		t.Fatalf("live output failed to cancel: %q %v", output, err)
	}
}
