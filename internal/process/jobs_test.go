//go:build linux || darwin

package process

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as a tiny HTTP server. Let the OS pick a free
// loopback port, then print the address just like a real server would.
func TestFixtureServer(t *testing.T) {
	if os.Getenv("GCODER_TEST_SERVER") != "1" {
		t.Skip("only run as a child of TestBackgroundServer")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("listening", listener.Addr())
	err = http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(os.Stderr, "request", r.URL.Path)
		fmt.Fprint(w, "hello from the server")
	}))
	t.Fatal(err)
}

func waitForStatus(t *testing.T, jobs *Jobs, id, expected string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		status, err := jobs.Status(id)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(status, expected) {
			return status
		}
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %q, got %q", expected, status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestBackgroundServer(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not installed")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"stop", "cancel", "session exit"} {
		t.Run(mode, func(t *testing.T) {
			var jobs Jobs
			defer jobs.StopAll()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			dir := t.TempDir()
			shell := Detect()
			// Keep Bash as the parent so cleanup must reach the child server.
			command := fmt.Sprintf("GCODER_TEST_SERVER=1 %q -test.run=^TestFixtureServer$; echo finished", binary)
			id, err := jobs.Start(ctx, shell, dir, command, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			status := waitForStatus(t, &jobs, id, "listening 127.0.0.1:")
			address := regexp.MustCompile(`127\.0\.0\.1:\d+`).FindString(status)
			if address == "" {
				t.Fatal(status)
			}
			body, err := shell.Run(ctx, dir, "curl -fsS http://"+address+"/health", 3*time.Second, nil, nil)
			if err != nil || body != "hello from the server" {
				t.Fatalf("curl: %q %v", body, err)
			}
			waitForStatus(t, &jobs, id, "request /health")

			switch mode {
			case "stop":
				for range 2 {
					result, err := jobs.Stop(id)
					if err != nil || !strings.Contains(result, "stopped") {
						t.Fatalf("%s %v", result, err)
					}
				}
			case "cancel":
				cancel()
				waitForStatus(t, &jobs, id, "stopped")
			case "session exit":
				jobs.StopAll()
			}
			// A successful rebind proves that the child released the port.
			listener, err := net.Listen("tcp", address)
			if err != nil {
				t.Fatal(err)
			}
			listener.Close()
		})
	}
}

func TestJobLimitsAndExit(t *testing.T) {
	var jobs Jobs
	defer jobs.StopAll()
	dir := t.TempDir()
	start := func(command string, timeout time.Duration) string {
		t.Helper()
		id, err := jobs.Start(t.Context(), Detect(), dir, command, timeout, nil)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	if _, err := jobs.Stop("1"); err == nil {
		t.Error("accepted an arbitrary PID")
	}
	failed := start("echo problem >&2; exit 7", 5*time.Second)
	if status := waitForStatus(t, &jobs, failed, "exit status 7"); !strings.Contains(status, "problem") {
		t.Fatal(status)
	}
	short := start("sleep 30", 100*time.Millisecond)
	waitForStatus(t, &jobs, short, "timed out")
	for range maxRunning {
		start("sleep 30", 30*time.Second)
	}
	if _, err := jobs.Start(t.Context(), Detect(), dir, "pwd", time.Second, nil); err == nil {
		t.Fatal("ignored job limit")
	}
}
