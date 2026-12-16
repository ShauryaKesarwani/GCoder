package agent

import "testing"

func TestInspectionScope(t *testing.T) {
	for prompt, want := range map[string]bool{
		"Explain the project architecture.":  true,
		"read-only: inspect this migration":  true,
		"Explain the error and fix it":       false,
		"Run tests and explain any failures": false,
	} {
		if inspectionRequest(prompt) != want {
			t.Error(prompt)
		}
	}
}
