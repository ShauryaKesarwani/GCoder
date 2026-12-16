package main

import (
	"testing"

	"gcoder/internal/agent"
	"gcoder/internal/permissions"
)

func TestSessionApproval(t *testing.T) {
	for _, command := range []string{"go test ./...", "python3 script.py", "ls ../", "ls /tmp", "ls -lh && whoami", "cat file", "rm file"} {
		run := &agent.Run{}
		if len(shellChoices(command)) != 2 || shellAnswer(run, command, "always") || len(run.Tools.AllowedCommands) != 0 {
			t.Fatalf("unsafe session approval: %s", command)
		}
		if !shellAnswer(run, command, "y") || len(run.Tools.AllowedCommands) != 0 {
			t.Fatalf("allow once remembered: %s", command)
		}
	}
	run := &agent.Run{}
	if shellAnswer(run, "go version", "n") || !shellAnswer(run, "go version", "always") {
		t.Fatal("wrong approval decision")
	}
	if permissions.Check("go version", run.Tools.AllowedCommands) != permissions.Allow ||
		permissions.Check("go version && whoami", run.Tools.AllowedCommands) != permissions.Ask {
		t.Fatal("approval was not exact")
	}
	if decision, _ := permissions.Evaluate("go version", (&agent.Run{}).Tools.AllowedCommands, "Bash", true); decision != permissions.Ask {
		t.Fatal("approval escaped its session")
	}
}
