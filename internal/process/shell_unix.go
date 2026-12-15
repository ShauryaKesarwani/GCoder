//go:build linux || darwin

package process

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func Detect() Shell {
	if path := executable("bash"); path != "" {
		return Shell{Name: "Bash", Path: path}
	}
	return Shell{}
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
