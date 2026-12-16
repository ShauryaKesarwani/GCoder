// Package permissions decides whether a command needs a human decision.
// It is a conservative guardrail, not a shell parser or an OS sandbox.
package permissions

import (
	"regexp"
	"slices"
	"strings"
)

type Decision string

const (
	Allow Decision = "allow"
	Ask   Decision = "ask"
	Deny  Decision = "deny"
)

// Reject obvious protected paths, workspace escapes, and privileged or
// destructive commands even if someone preapproved the entire string.
var blockedPath = regexp.MustCompile(`(?i)(^|[\s/\\:"'=;|&()])(\.\.|\.env[^/\\\s]*|\.ssh|\.gcoder|\.git)([\\/\s;"'|&()]|$)`)
var absolutePath = regexp.MustCompile(`(?i)(^|[\s"'=;|&()<>])(/|~|[a-z]:[\\/]|\\\\|\$home\b|\$env:userprofile\b)`)
var blockedProgram = regexp.MustCompile(`(?i)(^|[\s;&|()"'\x60])(sudo|su|doas|runas|shutdown|reboot|mkfs|diskpart|format-volume)([\s;&|()"'\x60]|$)`)
var wipe = regexp.MustCompile(`(?i)\b(rm\s+(-[a-z]+\s+)*(\*|\.)(\s|$)|git\s+(reset\s+--hard|clean\s+-[a-z]*f))`)

func Check(command string, preapproved []string) Decision {
	if strings.TrimSpace(command) == "" || strings.ContainsAny(command, "\x00\r\n") ||
		blockedPath.MatchString(command) || absolutePath.MatchString(command) || blockedProgram.MatchString(command) || wipe.MatchString(command) {
		return Deny
	}
	// Exact strings only. "ls && ..." and "ls $(...)" must never inherit
	// permission from "ls". Builds, tests and scripts can run project code.
	switch command {
	case "pwd", "ls", "ls -a", "ls -l", "ls -la", "ls -al", "git --version",
		"Get-Location", "Get-ChildItem":
		return Allow
	}
	if slices.Contains(preapproved, command) {
		return Allow
	}
	return Ask
}

// Rememberable deliberately accepts no paths, scripts, builds or shell syntax.
// This is a small read-only allowlist, not proof of OS-level confinement.
func Rememberable(command string) bool {
	switch command {
	case "ls -lh", "ls -lah", "ls -alh",
		"go version", "rustc --version", "cargo --version",
		"node --version", "python --version", "python3 --version",
		"curl --version", "git --version":
		return true
	}
	return false
}
