package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"gcoder/internal/agent"
)

// This is the outer loop: one line from the user, one answer from the agent.
// The inner loop in agent/loop.go may call the model several times per line.
func chat(ctx context.Context, conversation *agent.Run, input io.Reader, output io.Writer) (err error) {
	if err := conversation.Start(); err != nil {
		return err
	}
	defer func() { err = conversation.Finish(err) }()

	fmt.Fprintf(output, "GCoder · %d calls per prompt · /help for commands · Ctrl+C to exit\n", conversation.MaxTurns)
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, min(4096, conversation.ContextLimit)), conversation.ContextLimit)
	// Use the same scanner for both prompts so buffered input isn't lost.
	conversation.Tools.Confirm = func(ctx context.Context, command string) (bool, error) {
		choices := "[y allow once / N deny]"
		if len(shellChoices(command)) == 3 {
			choices = "[y allow once / N deny / a always allow this command (session)]"
		}
		fmt.Fprintf(output, "Run %q? %s ", command, choices)
		answer, err := readPrompt(ctx, scanner)
		answer = strings.ToLower(strings.TrimSpace(answer))
		if err != nil {
			return false, err
		}
		return shellAnswer(conversation, command, answer), nil
	}
	turn := 1
	showTurn := true
	for {
		if showTurn {
			fmt.Fprintf(output, "\n── Turn %d ──────────────────────────────\n", turn)
			showTurn = false
		}
		fmt.Fprint(output, "You> ")
		prompt, err := readPrompt(ctx, scanner)
		if err == io.EOF || err == context.Canceled {
			fmt.Fprintln(output)
			return nil
		}
		if err != nil {
			return err
		}
		if focus, ok := compactCommand(prompt); ok {
			status, err := conversation.Compact(ctx, focus)
			if err != nil {
				return err
			}
			fmt.Fprintln(output, status)
			continue
		}
		switch strings.TrimSpace(prompt) {
		case "":
			continue
		case "/help":
			fmt.Fprintln(output, "/todos    Show task progress\n/skills   List available skills\n/session  Show workspace and logs\n/resume   Recover previous workspace context before first prompt\n/compact [focus]  Summarize older context (may use one model call)\n/exit     End the session")
			continue
		case "/resume":
			fmt.Fprintln(output, conversation.Resume())
			continue
		case "/skills":
			catalog := conversation.Tools.Guidance.Catalog()
			if catalog == "" {
				catalog = "No skills found. Add .agents/skills/<name>/SKILL.md and restart."
			}
			fmt.Fprintln(output, conversation.Log.Clean(strings.TrimSpace(catalog)))
			continue
		case "/todos":
			fmt.Fprintln(output, conversation.Log.Clean(conversation.Tools.Todos.Display()))
			continue
		case "/session":
			fmt.Fprintf(output, "Workspace: %s\nSession: %s\n", conversation.Tools.Root.Name(), conversation.Log.Dir)
			continue
		case "/exit":
			return nil
		}
		turn++
		showTurn = true
		answer, err := conversation.Ask(ctx, prompt)
		if errors.Is(err, agent.ErrTurnLimit) {
			fmt.Fprintln(output, "Call limit reached for this prompt. Background jobs stopped. Send a follow-up to continue.")
			continue
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(output, "\nAgent>", answer); err != nil {
			return err
		}
	}
}

func compactCommand(prompt string) (string, bool) {
	fields := strings.Fields(prompt)
	if len(fields) == 0 || fields[0] != "/compact" {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(prompt), "/compact")), true
}

// A terminal read can block until Enter. Let Ctrl+C return immediately so
// the CLI can flush the summary and release the budget lock before exiting.
func readPrompt(ctx context.Context, scanner *bufio.Scanner) (string, error) {
	ready := make(chan bool, 1)
	go func() { ready <- scanner.Scan() }()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case ok := <-ready:
		if ok {
			return scanner.Text(), nil
		}
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", io.EOF
	}
}
