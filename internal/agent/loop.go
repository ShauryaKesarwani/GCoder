package agent

import (
	"context"
	"errors"
	"fmt"

	"gcoder/internal/provider/deepseek"
)

var ErrTurnLimit = errors.New("prompt turn limit reached")

// Ask resets only the current prompt's allowance. History, context, spend and
// summary counters belong to the whole conversation.
func (run *Run) Ask(ctx context.Context, prompt string) (string, error) {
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
	run.Tools.Jobs.StopAll()
	return "", ErrTurnLimit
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
	return nil
}
