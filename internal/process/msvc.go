package process

import (
	"os"
	"path/filepath"
	"strings"
)

// Read installed tool locations once. No installer, developer batch file,
// shell command or persistent environment change is needed.
func windowsBuildTools() (string, []string) {
	status, env, binDir := msvcEnvironment()
	path := os.Getenv("PATH")
	first, _, _ := strings.Cut(path, ";")
	if binDir != "" && !strings.EqualFold(first, binDir) {
		path = binDir + ";" + path
	}
	if executable("rustc.exe") != "" && executable("cargo.exe") != "" {
		return status, append(env, "PATH="+path)
	}
	bin := cargoBin()
	if bin == "" {
		return status + " Rust or Cargo not on the launch PATH. Check the shell before inferring a missing installation.", append(env, "PATH="+path)
	}
	// Append rather than override any explicitly selected Rust tools. Keep
	// the Microsoft linker first, including when the launcher is Git Bash.
	if path != "" {
		path += ";"
	}
	env = append(env, "PATH="+path+bin)
	return status + " Rust and Cargo executables found in " + bin + "; added to the child PATH. Verify versions before installing.", env
}

func cargoBin() string {
	home := os.Getenv("CARGO_HOME")
	if home == "" {
		home = filepath.Join(os.Getenv("USERPROFILE"), ".cargo")
	}
	bin := filepath.Join(home, "bin")
	if !filepath.IsAbs(bin) || !regularFile(filepath.Join(bin, "rustc.exe")) || !regularFile(filepath.Join(bin, "cargo.exe")) {
		return ""
	}
	return bin
}

func msvcEnvironment() (string, []string, string) {
	var env []string
	for _, name := range []string{
		"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "VSINSTALLDIR",
		"VCINSTALLDIR", "VCToolsInstallDir", "VCToolsVersion", "VisualStudioVersion",
		"WindowsSdkDir", "WindowsSDKVersion", "UniversalCRTSdkDir", "UCRTVersion",
		"INCLUDE", "LIB", "LIBPATH", "VSCMD_ARG_HOST_ARCH", "VSCMD_ARG_TGT_ARCH",
		"CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_LINKER",
	} {
		if value := os.Getenv(name); value != "" {
			env = append(env, name+"="+value)
		}
	}
	const advice = " GNU link.exe from Git Bash is not Microsoft's linker. If linking fails, try the x64 Native Tools Command Prompt for the existing Visual Studio installation and verify with a minimal build before suggesting installation."
	vs := os.Getenv("ProgramFiles")
	kits := os.Getenv("WindowsSdkDir")
	if !filepath.IsAbs(kits) && filepath.IsAbs(os.Getenv("ProgramFiles(x86)")) {
		kits = filepath.Join(os.Getenv("ProgramFiles(x86)"), "Windows Kits", "10")
	}
	var roots []string
	if dir := os.Getenv("VSINSTALLDIR"); filepath.IsAbs(dir) {
		roots = append(roots, dir)
	}
	if filepath.IsAbs(vs) {
		for _, year := range []string{"18", "2022"} {
			for _, edition := range []string{"Community", "Professional", "Enterprise", "BuildTools"} {
				roots = append(roots, filepath.Join(vs, "Microsoft Visual Studio", year, edition))
			}
		}
	}
	vc := os.Getenv("VCToolsInstallDir")
	if !hasCompiler(vc) {
		vc = ""
		for _, root := range roots {
			vc = latestDirectory(filepath.Join(root, "VC", "Tools", "MSVC"), hasCompiler)
			if vc != "" {
				break
			}
		}
	}
	if vc == "" {
		return "MSVC x64 not detected in standard directories; this does not prove it is missing." + advice, env, ""
	}
	bin := filepath.Join(vc, "bin", "Hostx64", "x64")
	if os.Getenv("CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_LINKER") == "" {
		env = append(env, "CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_LINKER="+filepath.Join(bin, "link.exe"))
	}
	status := "MSVC x64 cl.exe and link.exe found in " + bin + "."
	var sdk string
	if filepath.IsAbs(kits) {
		sdk = latestDirectory(filepath.Join(kits, "Lib"), func(dir string) bool {
			return regularFile(filepath.Join(dir, "um", "x64", "kernel32.lib")) && regularFile(filepath.Join(dir, "ucrt", "x64", "ucrt.lib"))
		})
	}
	if sdk == "" {
		return status + " Windows SDK x64 libraries not confirmed." + advice, env, bin
	}
	inc := filepath.Join(kits, "Include", filepath.Base(sdk))
	// Never mix x86 import libraries from a 32-bit developer prompt into
	// the x64 linker's search path.
	lib := []string{filepath.Join(vc, "lib", "x64"), filepath.Join(sdk, "um", "x64"), filepath.Join(sdk, "ucrt", "x64")}
	headers := []string{filepath.Join(vc, "include"), filepath.Join(inc, "ucrt"), filepath.Join(inc, "shared"), filepath.Join(inc, "um"), filepath.Join(inc, "winrt")}
	if !strings.EqualFold(os.Getenv("VSCMD_ARG_TGT_ARCH"), "x86") {
		if s := os.Getenv("LIB"); s != "" {
			lib = append(lib, s)
		}
		if s := os.Getenv("INCLUDE"); s != "" {
			headers = append(headers, s)
		}
	}
	env = append(env, "LIB="+strings.Join(lib, ";"), "INCLUDE="+strings.Join(headers, ";"), "VSCMD_ARG_TGT_ARCH=x64")
	return status + " Windows SDK " + filepath.Base(sdk) + " x64 libraries detected. Verify by compiling." + advice, env, bin
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func hasCompiler(dir string) bool {
	bin := filepath.Join(dir, "bin", "Hostx64", "x64")
	return filepath.IsAbs(dir) && regularFile(filepath.Join(bin, "cl.exe")) && regularFile(filepath.Join(bin, "link.exe"))
}

func latestDirectory(base string, valid func(string) bool) string {
	entries, _ := os.ReadDir(base)
	for i := len(entries) - 1; i >= 0; i-- {
		dir := filepath.Join(base, entries[i].Name())
		if entries[i].IsDir() && valid(dir) {
			return dir
		}
	}
	return ""
}
