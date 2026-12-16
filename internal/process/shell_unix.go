//go:build linux || darwin

package process

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

func Detect() Shell {
	shell := Shell{buildEnv: unixBuildEnv(runtime.GOOS)}
	if path := shell.lookup("bash"); path != "" {
		shell.Name, shell.Path = "Bash", path
	}
	return shell
}

// Non-login Bash does not source .profile or .zshrc. Keep the launcher's
// absolute search paths first and include install destinations even before
// they exist, so the next tool call can find a newly installed CLI.
func unixBuildEnv(platform string) []string {
	var paths []string
	seen := map[string]bool{}
	add := func(dir string) {
		if !filepath.IsAbs(dir) || strings.Contains(dir, ":") || seen[dir] {
			return
		}
		seen[dir] = true
		paths = append(paths, dir)
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		add(dir)
	}
	home := os.Getenv("HOME")
	cargo := os.Getenv("CARGO_HOME")
	if cargo == "" {
		cargo = filepath.Join(home, ".cargo")
	}
	add(filepath.Join(cargo, "bin"))
	add(filepath.Join(home, ".local", "bin"))
	var env []string
	if root := os.Getenv("CARGO_INSTALL_ROOT"); filepath.IsAbs(root) {
		add(filepath.Join(root, "bin"))
		env = append(env, "CARGO_INSTALL_ROOT="+root)
	}
	if platform == "darwin" {
		for _, prefix := range []string{"/opt/homebrew", "/usr/local"} {
			add(filepath.Join(prefix, "bin"))
			add(filepath.Join(prefix, "opt", "rustup", "bin"))
		}
		for _, name := range []string{"DEVELOPER_DIR", "SDKROOT", "MACOSX_DEPLOYMENT_TARGET"} {
			if value := os.Getenv(name); value != "" {
				env = append(env, name+"="+value)
			}
		}
	} else {
		add("/home/linuxbrew/.linuxbrew/bin")
	}
	for _, dir := range []string{"/usr/local/bin", "/usr/bin", "/bin"} {
		add(dir)
	}
	if value := os.Getenv("PKG_CONFIG_PATH"); value != "" {
		env = append(env, "PKG_CONFIG_PATH="+value)
	}
	return append(env, "PATH="+strings.Join(paths, ":"))
}

// Start the shell in its own process group. A negative PID addresses the
// whole group, including ordinary children such as a build's compiler.
func start(cmd *exec.Cmd) (func(), error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// Also clean up children left behind by a normally exiting shell.
	return func() { _ = cmd.Cancel() }, nil
}
