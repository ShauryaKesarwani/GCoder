package agent

import (
	"strings"
	"testing"

	"gcoder/internal/process"
)

func TestSystemPromptLayers(t *testing.T) {
	message := systemPrompt("/workspace", process.Shell{Name: "Bash"})
	if message.Role != "system" {
		t.Fatalf("role = %q", message.Role)
	}
	previous := -1
	for _, section := range []string{"<workflow>", "<safety>", "<tools>", "<commands>", "<verification>", "<response>", "<environment>"} {
		index := strings.Index(message.Content, section)
		if index <= previous {
			t.Fatalf("missing or out-of-order section %s", section)
		}
		previous = index
	}
	for _, text := range []string{
		"Preserve unrelated user changes",
		"Never bypass a denial",
		"without supporting tool results",
		"Workspace: /workspace. Shell: Bash.",
	} {
		if !strings.Contains(message.Content, text) {
			t.Errorf("missing guidance: %s", text)
		}
	}
	if again := systemPrompt("/workspace", process.Shell{Name: "Bash"}); again.Content != message.Content {
		t.Fatal("unchanged environment produced different prompt")
	}
}

func TestSystemPromptWithoutShell(t *testing.T) {
	message := systemPrompt("/workspace", process.Shell{})
	if !strings.Contains(message.Content, "Shell: unavailable.") {
		t.Fatal("missing unavailable shell notice")
	}
	if strings.Contains(message.Content, "<commands>") || strings.Contains(message.Content, "bash start") {
		t.Fatal("advertised shell instructions without a shell")
	}
}
