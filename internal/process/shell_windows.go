package process

import (
	"os"
	"path/filepath"
	"runtime"
)

// Don't pick an arbitrary bash.exe from PATH: it may be the WSL launcher.
// A Git for Windows installation includes both Bash and its MSYS runtime.
func Detect() Shell {
	shell := detectShell()
	if runtime.GOARCH == "amd64" {
		shell.Toolchain, shell.buildEnv = windowsBuildTools()
	}
	return shell
}

func detectShell() Shell {
	var roots []string
	if git := executable("git.exe"); git != "" {
		dir := filepath.Dir(filepath.Dir(git))
		// git.exe may live in cmd, bin or mingw64/bin.
		roots = append(roots, dir, filepath.Dir(dir))
	}
	for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		dir := os.Getenv(name)
		if !filepath.IsAbs(dir) {
			continue
		}
		if name == "LOCALAPPDATA" {
			dir = filepath.Join(dir, "Programs")
		}
		roots = append(roots, filepath.Join(dir, "Git"))
	}
	for _, root := range roots {
		bash := executable(filepath.Join(root, "bin", "bash.exe"))
		msys, err := os.Stat(filepath.Join(root, "usr", "bin", "msys-2.0.dll"))
		if bash != "" && err == nil && msys.Mode().IsRegular() && executable(filepath.Join(root, "usr", "bin", "bash.exe")) != "" {
			return Shell{Name: "Git Bash", Path: bash}
		}
	}
	for _, name := range []string{"pwsh.exe", "powershell.exe"} {
		if path := executable(name); path != "" {
			return Shell{Name: "PowerShell", Path: path}
		}
	}
	return Shell{}
}
