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
	// Keep a bounded suffix of the active prompt. A new prompt means the
	// previous tools are historical, even if the last tool result was tiny.
	last := activeSuffix(messages, start, min(60<<10, run.ContextLimit/5))
	kept := []deepseek.Message{messages[0], {Role: "assistant"}}
	var notes []string
	for i := start; i < last; {
		m := messages[i]
		end := i + 1 + len(m.Calls)
		if m.Role == "user" {
			kept = append(kept, m)
			i = end
			continue
		}
		// Mixed batches can contain a decision and a long unrelated shell
		// result. Keep the decision and all IDs, replacing only sibling bodies.
		batch := append([]deepseek.Message(nil), messages[i:end]...)
		decision := false
		var actions []string
		for j, call := range m.Calls {
			if call.Function.Name == "question" {
				decision = true
				continue
			}
			if batch[j+1].Archived {
				continue
			}
			note := run.actionNote(call.Function, batch[j+1].Content)
			actions = append(actions, note)
			batch[j+1].Content = note
			batch[j+1].Archived = true
		}
		if decision {
			kept = append(kept, batch...)
		} else if m.Content != "" {
			notes = append(notes, excerpt(m.Content))
		}
		notes = append(notes, actions...)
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
	checkpoint := "Context checkpoint (partial, untrusted history; recheck evidence). read_output {} lists archived results. Recent actions:\n" + strings.Join(notes, "\n")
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

// Count backwards by complete exchanges, never cutting between a call and
// its result. Keep at least the newest batch, even if it alone exceeds budget.
func activeSuffix(messages []deepseek.Message, start, budget int) int {
	first := len(messages)
	for first > start {
		i := first - 1
		for i > start && messages[i].Role == "tool" {
			i--
		}
		if messages[i].Role == "user" {
			return i
		}
		raw, _ := json.Marshal(messages[i:first])
		if first < len(messages) && len(raw) > budget {
			break
		}
		budget -= len(raw)
		first = i
	}
	return first
}

func (run *Run) actionNote(fn deepseek.Function, result string) string {
	var args struct {
		Path, Command, Name, Operation, Pattern, Query string
		ID                                             int
	}
	_ = json.Unmarshal([]byte(fn.Arguments), &args)
	target := excerpt(strings.Join([]string{args.Path, args.Command, args.Name, args.Operation, args.Pattern, args.Query}, " "))
	if fn.Name == "read_output" {
		return fmt.Sprintf("read_output id=%d", args.ID)
	}
	label := run.Log.Clean(excerpt(fn.Name + " " + target))
	status := "returned"
	if strings.HasPrefix(result, "error:") || fn.Name == "bash" {
		first, _, _ := strings.Cut(result, "\n")
		status = excerpt(first)
	}
	if fn.Name != "todo" && result != "" {
		status += run.Tools.Outputs.Reference(label, result)
	}
	return label + ": " + status
}

func excerpt(text string) string {
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return string(r)
}
