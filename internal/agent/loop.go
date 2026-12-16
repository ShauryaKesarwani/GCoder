package agent

import (
	"context"
	"errors"
	"fmt"

	"gcoder/internal/provider/deepseek"
)

var ErrTurnLimit = errors.New("prompt turn limit reached")

// Ask handles one user prompt. The terminal can call it again for a follow-up.
func (run *Run) Ask(ctx context.Context, prompt string) (string, error) {
	run.repeats = guard{}
	run.promptCalls = 0
	run.promptLimited = false
	run.stats.Prompts++
	run.appendMessage(deepseek.Message{Role: "user", Content: prompt})

	for run.promptCalls < run.MaxTurns {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		reply, err := run.callModel(ctx)
		if err != nil {
			return "", err
		}
		run.appendMessage(reply)

		// A valid reply without tool calls answers this question.
		if len(reply.Calls) == 0 {
			return run.Log.Clean(reply.Content), nil
		}
		if reply.Content != "" {
			fmt.Fprintln(run.Progress, run.Log.Clean(reply.Content))
		}

		// Return every result in the batch before calling the model again.
		if err := run.executeTools(ctx, reply.Calls); err != nil {
			return "", err
		}
		run.warnAboutBudget()
	}
	run.stats.PromptLimits++
	run.promptLimited = true
	run.Tools.Jobs.StopAll()
	return "", ErrTurnLimit
}

func (run *Run) appendMessage(message deepseek.Message) {
	run.request.Messages = append(run.request.Messages, message)
}
