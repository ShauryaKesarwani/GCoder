package process

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowsShellSelection(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA", "PATH"} {
		t.Setenv(name, dir)
	}
	add := func(relative string) {
		path := filepath.Join(dir, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	add("bash.exe")
	add("powershell.exe")
	add("Git/bin/bash.exe")
	if Detect().Name != "PowerShell" {
		t.Fatal("accepted standalone bash.exe or an incomplete Git installation")
	}
	add("Git/usr/bin/msys-2.0.dll")
	add("Git/usr/bin/bash.exe")
	if Detect().Name != "Git Bash" {
		t.Fatal("expected Git Bash before PowerShell")
	}
}

func TestWindowsManagedShell(t *testing.T) {
	shell := Detect()
	if shell.Path == "" {
		t.Skip("no shell installed")
	}
	result, err := shell.Run(t.Context(), t.TempDir(), "echo hello", 10*time.Second, nil, nil)
	if err != nil || !strings.Contains(result, "hello") {
		t.Fatalf("%q %v", result, err)
	}
	command := "sleep 20"
	if shell.Name == "PowerShell" {
		command = "Start-Sleep -Seconds 20"
	}
	_, err = shell.Run(t.Context(), t.TempDir(), command, time.Second, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout, got %v", err)
	}
}
