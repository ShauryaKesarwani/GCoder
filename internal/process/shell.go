// Package process runs foreground commands and session-owned background jobs.
// The caller decides permissions.
package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// Detect selects one shell at startup. Never retry a failed command in another shell.
type Shell struct {
	Name         string
	Path         string
	CaptureBytes int
	Toolchain    string
	buildEnv     []string
}

// LookPath rejects programs found via a relative PATH entry. In particular,
// don't use a shell or runtime supplied by the model's workspace.
func executable(name string) string {
	path, err := exec.LookPath(name)
	if err != nil || !filepath.IsAbs(path) {
		return ""
	}
	return path
}

func Runtimes() []string {
	var names []string
	for _, name := range []string{"git", "go", "cargo", "rustc", "rustup", "loco", "python3", "python", "node", "npm", "curl", "winget", "brew", "apt-get", "dnf", "pacman"} {
		if executable(name) != "" {
			names = append(names, name)
		}
	}
	return names
}

func GitAdvice() string {
	if executable("git") != "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		return "Git not on PATH. Install full Git for Windows from https://git-scm.com/download/win for Git Bash."
	}
	return "Git not on PATH. Install Git with your system package manager to enable Git commands."
}

// Build a fresh environment instead of copying every credential and shell
// startup variable from the user's session.
func commandEnv() []string {
	var env []string
	for _, name := range []string{
		"PATH", "HOME", "USER", "LANG", "LC_ALL", "TMPDIR", "TMP", "TEMP",
		"GOPATH", "GOROOT", "GOCACHE", "GOMODCACHE", "CARGO_HOME", "RUSTUP_HOME",
		"USERPROFILE", "SystemRoot", "ComSpec", "PATHEXT", "LOCALAPPDATA", "APPDATA",
	} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return append(env, "NO_COLOR=1", "TERM=dumb", "GIT_TERMINAL_PROMPT=0")
}

// Both modes start exactly the same way. Only who waits for the command differs.
func (shell Shell) launch(ctx context.Context, dir, command string, output *capture) (*exec.Cmd, func(), error) {
	args := []string{"--noprofile", "--norc", "-c", command}
	if shell.Name == "PowerShell" {
		args = []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command",
			"$ErrorActionPreference='Stop'; " + command + "\nif (!$?) { exit 1 }; exit $LASTEXITCODE"}
	}
	cmd := exec.CommandContext(ctx, shell.Path, args...)
	cmd.Dir = dir
	cmd.Env = commandEnv()
	// os/exec keeps the last value of a duplicate variable, so a detected
	// toolchain can put the Microsoft linker ahead of Git's coreutils link.
	cmd.Env = append(cmd.Env, shell.buildEnv...)
	// Using one writer makes os/exec serialize writes from stdout and stderr.
	cmd.Stdout = output
	cmd.Stderr = output
	// A child can inherit the pipes and keep them open after its parent exits.
	cmd.WaitDelay = time.Second
	cleanup, err := start(cmd)
	return cmd, cleanup, err
}

// Run waits here, so the agent gets the exit status and diagnostics together.
func (shell Shell) Run(ctx context.Context, dir, command string, timeout time.Duration, clean func(string) string, live func(string)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	output := &capture{clean: clean, live: live, limit: shell.CaptureBytes}
	cmd, cleanup, err := shell.launch(ctx, dir, command, output)
	if err != nil {
		return "", err
	}
	defer cleanup()
	err = cmd.Wait()
	text := output.finish()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return text, fmt.Errorf("command timed out after %s", timeout)
	case ctx.Err() != nil:
		return text, ctx.Err()
	case errors.Is(err, exec.ErrWaitDelay):
		return text, errors.New("child kept output open; use foreground commands only")
	default:
		return text, err
	}
}
