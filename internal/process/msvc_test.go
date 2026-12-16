package process

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativePromptFindsRustAndMSVC(t *testing.T) {
	base := t.TempDir()
	vc := filepath.Join(base, "Visual Studio", "VC", "Tools", "MSVC", "14.42.34433")
	msvc := filepath.Join(vc, "bin", "Hostx64", "x64")
	t.Setenv("USERPROFILE", base)
	t.Setenv("CARGO_HOME", "")
	t.Setenv("VCToolsInstallDir", vc)
	t.Setenv("PATH", msvc)
	cargo := filepath.Join(base, ".cargo", "bin")
	for _, path := range []string{filepath.Join(msvc, "cl.exe"), filepath.Join(msvc, "link.exe"), filepath.Join(cargo, "rustc.exe"), filepath.Join(cargo, "cargo.exe")} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	status, env := windowsBuildTools()
	var paths []string
	for _, entry := range env {
		if p, ok := strings.CutPrefix(entry, "PATH="); ok {
			paths = append(paths, p)
		}
	}
	if len(paths) != 1 || !strings.HasPrefix(paths[0], msvc+";") || !strings.HasSuffix(paths[0], ";"+cargo) || !strings.Contains(status, "Rust and Cargo") || os.Getenv("PATH") != msvc {
		t.Fatal("did not combine toolchains in child PATH", paths)
	}
	t.Setenv("CARGO_HOME", "relative")
	if cargoBin() != "" {
		t.Fatal("accepted workspace-relative Cargo location")
	}
}

func TestVisualStudioCommunityX64(t *testing.T) {
	// Mirror the Windows directory layout in a temporary tree. No tools run.
	base := t.TempDir()
	for _, name := range []string{"VSINSTALLDIR", "WindowsSdkDir", "VCToolsInstallDir", "CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_LINKER"} {
		t.Setenv(name, "")
	}
	t.Setenv("ProgramFiles", base)
	t.Setenv("ProgramFiles(x86)", base)
	t.Setenv("VSCMD_ARG_TGT_ARCH", "x86")
	t.Setenv("LIB", "old-x86")
	t.Setenv("RESPAN_API_KEY", "must-not-leak")
	vc := filepath.Join(base, "Microsoft Visual Studio", "2022", "Community", "VC", "Tools", "MSVC", "14.42.34433")
	bin := filepath.Join(vc, "bin", "Hostx64", "x64")
	sdk := filepath.Join(base, "Windows Kits", "10", "Lib", "10.0.22621.0")
	add := func(path string) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	add(filepath.Join(vc, "bin", "Hostx86", "x86", "cl.exe"))
	if status, _ := windowsBuildTools(); !strings.Contains(status, "not detected") {
		t.Fatal("accepted x86 as x64")
	}
	add(filepath.Join(bin, "cl.exe"))
	add(filepath.Join(bin, "link.exe"))
	add(filepath.Join(sdk, "um", "x64", "kernel32.lib"))
	add(filepath.Join(sdk, "ucrt", "x64", "ucrt.lib"))
	status, env := windowsBuildTools()
	got := map[string]string{}
	for _, v := range env {
		k, val, _ := strings.Cut(v, "=")
		got[k] = val
	}
	if !strings.Contains(status, "10.0.22621.0") || !strings.HasPrefix(got["PATH"], bin+";") || got["CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_LINKER"] != filepath.Join(bin, "link.exe") || !strings.Contains(got["LIB"], sdk) || strings.Contains(got["LIB"], "old-x86") || got["RESPAN_API_KEY"] != "" {
		t.Fatal("bad x64 build environment", status)
	}
}
