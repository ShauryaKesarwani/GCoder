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
var blockedPath = regexp.MustCompile(`(?i)(^|[\s/\\:"'=;|&()<>])(\.\.|\.env[^/\\\s]*|\.ssh|\.gcoder|\.git)([\\/\s;"'|&()<>]|$)`)
var nullDevice = regexp.MustCompile(`(^|[\s"'<>])/dev/null([\s"';|&]|$)`)
var absolutePath = regexp.MustCompile(`(?i)(^|[\s"'=;|&()<>])(/|~|[a-z]:[\\/]|\\\\|\$home\b|\$env:userprofile\b)`)
var blockedProgram = regexp.MustCompile(`(?i)(^|[\s;&|()"'\x60])(sudo|su|doas|runas|shutdown|reboot|mkfs|diskpart|format-volume)([\s;&|()"'\x60]|$)`)
var wipe = regexp.MustCompile(`(?i)\b(rm\s+(-[a-z]+\s+)*(\*|\.)(\s|$)|git\s+(reset\s+--hard|clean\s+-[a-z]*f))`)
var terminate = regexp.MustCompile(`(?i)(^|[\s;&|()"'/\\])(taskkill(\.exe)?|stop-process|kill|killall|pkill|tskill)([\s;&|()"']|$)`)

func Check(command string, preapproved []string) Decision {
	decision, _ := Evaluate(command, preapproved, "Bash", false)
	return decision
}

func Evaluate(command string, preapproved []string, shell string, strict bool) (Decision, string) {
	switch {
	case strings.TrimSpace(command) == "" || strings.ContainsAny(command, "\x00\r\n"):
		return Deny, "use a single nonempty command line"
	case blockedPath.MatchString(command):
		return Deny, "protected path or parent traversal; stay in the workspace"
	case terminate.MatchString(command):
		return Deny, "direct process termination; use bash list and stop with a session job ID"
	case absolutePath.MatchString(nullDevice.ReplaceAllString(command, "${1}null${2}")):
		return Deny, "absolute or home path; use workspace-relative paths (/dev/null is allowed)"
	case blockedProgram.MatchString(command):
		return Deny, "privileged or system command"
	case wipe.MatchString(command):
		return Deny, "destructive cleanup or reset"
	}
	switch command {
	case "pwd", "ls", "ls -a", "ls -l", "ls -la", "ls -al", "git --version",
		"Get-Location", "Get-ChildItem":
		return Allow, ""
	}
	if slices.Contains(preapproved, command) {
		return Allow, ""
	}
	if !strict && routine(command, shell) {
		return Allow, ""
	}
	return Ask, "outside the automatic command list"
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
