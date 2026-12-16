package agent

import (
	"errors"

	"gcoder/internal/provider/deepseek"
	"gcoder/internal/tools"
)

// The conversation is append-only between checkpoints. A slice header is
// enough to retain the old prefix, without copying every result on each turn.
type turnBoundary struct {
	prompt                                        string
	messages                                      []deepseek.Message
	todos                                         tools.TodoSnapshot
	historyLen, usedTokens, estimate, promptCalls int
	checkpoint                                    bool
	actions                                       []string
	summary                                       string
}

func (run *Run) rememberTurn(prompt string) {
	b := turnBoundary{prompt: prompt, messages: run.request.Messages, todos: run.Tools.Todos.Snapshot(),
		historyLen: run.historyLen, usedTokens: run.usedTokens, estimate: run.stats.ContextEstimate, promptCalls: run.promptCalls,
		checkpoint: run.hasCheckpoint, actions: run.recentActions, summary: run.lastSummary}
	if len(run.turns) == 20 {
		run.turns[0] = turnBoundary{}
		run.turns = run.turns[1:]
	}
	run.turns = append(run.turns, b)
}

// Revert branches the active conversation only. Spending, usage, workspace
// files and running processes reflect real actions and are never rewound.
func (run *Run) Revert(n int) (prompt string, estimate int, err error) {
	if n < 1 || n > len(run.turns) {
		return "", 0, errors.New("not enough turns in this session to revert")
	}
	i := len(run.turns) - n
	b := run.turns[i]
	if err := run.Log.Write("history.jsonl", map[string]any{"role": "revert", "keep": b.historyLen, "turns": n}); err != nil {
		return "", 0, err
	}
	run.request.Messages = b.messages[:len(b.messages):len(b.messages)]
	run.historyLen, run.usedTokens = b.historyLen, b.usedTokens
	run.stats.ContextEstimate, run.promptCalls = b.estimate, b.promptCalls
	run.hasCheckpoint, run.recentActions, run.lastSummary = b.checkpoint, b.actions, b.summary
	run.promptLimited = false
	run.Tools.Todos.Restore(b.todos)
	clear(run.turns[i:])
	run.turns = run.turns[:i]
	return b.prompt, b.estimate, run.saveTodos()
}
