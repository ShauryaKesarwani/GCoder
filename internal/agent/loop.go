package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gcoder/internal/provider/deepseek"
)

var ErrTurnLimit = errors.New("prompt turn limit reached")

// Ask resets only the current prompt's allowance. History, context, spend and
// summary counters belong to the whole conversation.
func (run *Run) Ask(ctx context.Context, prompt string) (string, error) {
	run.Tools.InspectOnly = inspectionRequest(prompt)
	if run.EnableRevert {
		run.rememberTurn(prompt)
	}
	run.repeats = guard{}
	run.promptCalls = 0
	run.promptLimited = false
	run.stats.Prompts++
	if err := run.appendMessage(deepseek.Message{Role: "user", Content: prompt}); err != nil {
		return "", err
	}
	run.Tools.Todos.Begin(run.Log.Clean(prompt))
	if err := run.saveTodos(); err != nil {
		return "", err
	}

	reminded := false
	for run.promptCalls < run.MaxTurns {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		reply, err := run.callModel(ctx)
		if err != nil {
			return "", err
		}
		if err := run.appendMessage(reply); err != nil {
			return "", err
		}

		// A valid reply without tool calls answers this question.
		if len(reply.Calls) == 0 {
			// Some models still ask in prose. Allow one metered correction
			// with room for both the decision and its follow-up.
			if run.Tools.Ask != nil && !reminded && run.MaxTurns-run.promptCalls >= 2 && proseDecision(reply.Content) {
				fmt.Fprintln(run.Progress, "  Agent ·", run.Log.Clean(reply.Content))
				reminded = true
				if err := run.appendMessage(deepseek.Message{Role: "user", Content: "[GCoder reminder, not a user response] Present that decision with the question tool now. Include a defer option for setup. Nothing has been approved. Do not run other tools until the user answers."}); err != nil {
					return "", err
				}
				continue
			}
			if run.Tools.Todos.FinishReply() {
				if err := run.saveTodos(); err != nil {
					return "", err
				}
			}
			return run.Log.Clean(reply.Content), nil
		}
		if reply.Content != "" {
			fmt.Fprintln(run.Progress, "  Agent ·", run.Log.Clean(reply.Content))
		}

		// Return every result in the batch before calling the model again.
		if err := run.executeTools(ctx, reply.Calls); err != nil {
			return "", err
		}
		if err := run.warnAboutBudget(); err != nil {
			return "", err
		}
	}
	run.stats.PromptLimits++
	run.promptLimited = true
	if !run.Tools.InspectOnly {
		run.Tools.Jobs.StopAll()
	}
	return "", ErrTurnLimit
}

// A narrow guard for standalone explanation requests, even if a checkpoint
// still contains unfinished implementation todos. Re-evaluate on each turn.
func inspectionRequest(prompt string) bool {
	text := strings.ToLower(strings.TrimSpace(prompt))
	text = strings.TrimPrefix(text, "please ")
	if strings.HasPrefix(text, "read-only:") {
		return true
	}
	for _, prefix := range []string{"explain ", "describe ", "summarize ", "summarise ", "how does ", "can you explain ", "what is "} {
		if strings.HasPrefix(text, prefix) {
			for _, action := range []string{"and fix ", "and implement ", "and update ", "and run ", "and change ", "and add ", "and write ", "then "} {
				if strings.Contains(text, action) {
					return false
				}
			}
			return true
		}
	}
	return false
}

// Limit the reminder to direct requests for a choice, not every question
// mark in code, documentation, or a quoted example.
func proseDecision(text string) bool {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for _, line := range lines[max(0, len(lines)-2):] {
		line = strings.ToLower(strings.TrimLeft(line, " \t*#"))
		if !strings.Contains(line, "?") {
			continue
		}
		for _, prefix := range []string{"shall i ", "should i ", "would you like me to ", "do you want me to ", "which option ", "which would you prefer", "which do you prefer"} {
			if strings.HasPrefix(line, prefix) {
				return true
			}
		}
	}
	return false
}

func (run *Run) appendMessage(message deepseek.Message) error {
	// Keep one ordered, sanitized transcript alongside the full HTTP trace.
	// Provider reasoning is needed for in-memory replay, never for this file.
	entry := message
	entry.Reasoning = nil
	if err := run.Log.Write("history.jsonl", entry); err != nil {
		return err
	}
	run.request.Messages = append(run.request.Messages, message)
	run.historyLen++
	return nil
}
