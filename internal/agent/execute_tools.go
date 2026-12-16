package agent

import (
	"context"
	"errors"
	"fmt"
	"io"

	"gcoder/internal/provider/deepseek"
	"gcoder/internal/tools"
)

func (run *Run) executeTools(ctx context.Context, calls []deepseek.Call) error {
	stalled := false
	for i, call := range calls {
		if err := ctx.Err(); err != nil {
			return run.interruptBatch(calls[i:], err)
		}
		function := call.Function
		fmt.Fprintf(run.Progress, "  tool %q: ", run.Log.Clean(function.Name))
		var result string
		var err error
		if stalled {
			err = errors.New("skipped: repetition limit")
		} else {
			result, err = run.Tools.Run(ctx, function)
			if ctx.Err() != nil {
				return run.interruptBatch(calls[i:], ctx.Err())
			}
			if errors.Is(err, io.EOF) {
				return err
			}
		}

		// A tool error is feedback for the model, not a failed HTTP request.
		if err != nil {
			run.stats.ToolFailure++
			failure := "error: " + err.Error()
			fmt.Fprintln(run.Progress, run.Log.Clean(failure))
			// Keep compiler diagnostics even when the command failed.
			if result != "" {
				failure += "\n" + result
			}
			result = failure
		} else {
			run.stats.ToolSuccess++
			fmt.Fprintln(run.Progress, "ok")
			if function.Name == "todo" {
				fmt.Fprintln(run.Progress, run.Log.Clean(result))
				if err := run.saveTodos(); err != nil {
					return err
				}
			}
		}
		result = run.Log.Clean(result)
		repeats := run.repeats.observe(function, result)
		if function.Name != "read_output" && function.Name != "question" {
			result = run.Tools.Outputs.Preview(run.Log.Clean(excerpt(function.Name)), result)
		}
		result = tools.Bound(result)
		switch repeats {
		case 3:
			result += "\nRepeated identical action. Change approach or finish."
		case 5:
			stalled = true
		}
		message := deepseek.Message{Role: "tool", CallID: call.ID, Content: result}
		if err := run.appendMessage(message); err != nil {
			return err
		}
		if err := run.Log.Write("session.jsonl", message); err != nil {
			return err
		}
	}
	if stalled {
		return errors.New("repetition limit reached")
	}
	return nil
}

// A subsequent prompt must never replay a dangling assistant tool call.
// The currently running operation may already have had side effects.
func (run *Run) interruptBatch(calls []deepseek.Call, cause error) error {
	for _, call := range calls {
		m := deepseek.Message{Role: "tool", CallID: call.ID, Content: "error: interrupted by user; outcome unverified. Check state before retrying."}
		if err := run.appendMessage(m); err != nil {
			return err
		}
		if err := run.Log.Write("session.jsonl", m); err != nil {
			return err
		}
	}
	return cause
}

func (run *Run) saveTodos() error {
	snapshot := run.Tools.Todos.Snapshot()
	run.stats.TodosTotal = snapshot.Total
	run.stats.TodosCompleted = snapshot.Completed
	return run.Log.Write("todos.jsonl", snapshot)
}
