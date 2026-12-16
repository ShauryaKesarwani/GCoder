package main

import (
	"gcoder/internal/agent"
	"gcoder/internal/permissions"
)

func shellChoices(command string) []string {
	options := []string{"Deny", "Allow once"}
	if permissions.Rememberable(command) {
		options = append(options, "Always allow this command (session)")
	}
	return options
}

func shellAnswer(run *agent.Run, command, answer string) bool {
	switch answer {
	case "y", "yes", "2", "Allow once":
		return true
	case "a", "always", "3", "Always allow this command (session)":
		if permissions.Rememberable(command) {
			run.Tools.AllowedCommands = append(run.Tools.AllowedCommands, command)
			return true
		}
	}
	return false
}
