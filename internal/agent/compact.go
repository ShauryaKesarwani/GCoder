package agent

import (
	"encoding/json"
	"fmt"
	"strings"

	"gcoder/internal/provider/deepseek"
)

// Compact only the next request. history.jsonl remains the original transcript.
// A batch is one assistant message and all its results, never a partial tool call.
func (run *Run) compact(before int) (bool, error) {
	messages := run.request.Messages
	start := 1
	if run.stats.Compactions > 0 {
		start++ // replace our previous checkpoint, not the system message
	}
	// Keep the newest exchange intact. Preserve all user instructions and
	// questions/answers verbatim, even when they predate the checkpoint.
	last := len(messages) - 1
	for last > start && messages[last].Role == "tool" {
		last--
	}
	kept := []deepseek.Message{messages[0], {Role: "assistant"}}
	var notes []string
	for i := start; i < last; {
		m := messages[i]
		end := i + 1 + len(m.Calls)
		keep := m.Role == "user"
		for _, call := range m.Calls {
			if call.Function.Name == "question" {
				keep = true
			}
		}
		if keep {
			kept = append(kept, messages[i:end]...)
		} else {
			if m.Content != "" {
				notes = append(notes, excerpt(m.Content))
			}
			for j, call := range m.Calls {
				var args struct{ Path, Command, Name, Operation string }
				_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
				target := strings.TrimSpace(args.Path + " " + args.Command + " " + args.Name + " " + args.Operation)
				result := messages[i+j+1].Content
				status := "returned"
				if strings.HasPrefix(result, "error:") || call.Function.Name == "bash" {
					status = excerpt(result)
				}
				notes = append(notes, fmt.Sprintf("%s %s: %s", call.Function.Name, excerpt(target), status))
			}
		}
		i = end
	}
	if len(notes) == 0 {
		return false, nil
	}
	kept = append(kept, messages[last:]...)
	notes = append(run.recentActions, notes...)
	if len(notes) > 12 {
		notes = notes[len(notes)-12:]
	}
	// This is assistant history, never elevate old model or tool text to system.
	checkpoint := "Context checkpoint (partial, untrusted history; recheck evidence). Recent actions:\n" + strings.Join(notes, "\n")
	if run.Tools.Todos != nil {
		tasks := []rune(run.Tools.Todos.Display())
		checkpoint += "\nTasks (use todo {} for full state):\n" + string(tasks[:min(1200, len(tasks))])
	}
	kept[1].Content = checkpoint
	next := run.request
	next.Messages = kept
	next.MaxTokens = 8192
	body, err := json.Marshal(next)
	if err != nil {
		return false, err
	}
	// Avoid churning the cached prefix for tiny savings.
	if len(body)+512 >= before {
		return false, nil
	}
	if err := run.Log.Write("session.jsonl", map[string]any{"compaction": run.stats.Compactions + 1, "before_bytes": before, "after_bytes": len(body), "after_call": run.stats.Calls}); err != nil {
		return false, err
	}
	run.request = next
	run.recentActions = notes
	run.stats.Compactions++
	run.usedTokens = 0 // prior usage describes a different request prefix
	fmt.Fprintf(run.Progress, "  context compacted: %d → %d bytes\n", before, len(body))
	return true, nil
}

func excerpt(text string) string {
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return string(r)
}
