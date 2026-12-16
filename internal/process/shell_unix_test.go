//go:build linux || darwin

package process

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestUnixToolPath(t *testing.T) {
	for _, platform := range []string{"linux", "darwin"} {
		t.Run(platform, func(t *testing.T) {
			home := t.TempDir()
			cargo := filepath.Join(home, ".cargo")
			if platform == "darwin" {
				cargo = filepath.Join(home, "Custom Cargo")
			}
			t.Setenv("HOME", home)
			t.Setenv("CARGO_HOME", "")
			if platform == "darwin" {
				t.Setenv("CARGO_HOME", cargo)
			}
			t.Setenv("CARGO_INSTALL_ROOT", filepath.Join(home, "install root"))
			t.Setenv("PATH", "relative::/usr/bin:/bin")
			t.Setenv("SDKROOT", "/example/sdk")
			makeTool := func(dir, name string) {
				bin := filepath.Join(dir, "bin")
				if err := os.MkdirAll(bin, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho "+name+"-fixture\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			makeTool(cargo, "cargo")
			shell := Shell{Name: "Bash", Path: "/bin/bash", buildEnv: unixBuildEnv(platform)}
			if !slices.Contains(shell.Runtimes(), "cargo") || shell.lookup("cargo") != filepath.Join(cargo, "bin", "cargo") {
				t.Fatal("missing Cargo in startup environment")
			}
			// Simulate a user-approved installation after shell discovery.
			makeTool(os.Getenv("CARGO_INSTALL_ROOT"), "gcoder-demo")
			out, err := shell.Run(t.Context(), home, "cargo && gcoder-demo", 5*time.Second, nil, nil)
			if err != nil || out != "cargo-fixture\ngcoder-demo-fixture\n" {
				t.Fatal(out, err)
			}
			env := strings.Join(shell.buildEnv, "\n")
			if strings.Contains(env, "relative") || strings.Contains(env, "::") || os.Getenv("PATH") != "relative::/usr/bin:/bin" {
				t.Fatal("unsafe or modified parent path")
			}
			if platform == "darwin" && (!strings.Contains(env, "/opt/homebrew/bin") || !strings.Contains(env, "SDKROOT=/example/sdk")) {
				t.Fatal("missing macOS environment")
			}
		})
	}
}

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
