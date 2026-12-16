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

	fmt.Fprintln(output, "Type a prompt. Ctrl+C or Ctrl+D exits.")
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), conversation.ContextLimit)
	// Use the same scanner for both prompts so buffered input isn't lost.
	conversation.Tools.Confirm = func(ctx context.Context, command string) (bool, error) {
		fmt.Fprintf(output, "Run %q? [y/N] ", command)
		answer, err := readPrompt(ctx, scanner)
		answer = strings.ToLower(strings.TrimSpace(answer))
		return answer == "y" || answer == "yes", err
	}
	for {
		fmt.Fprint(output, "\nYou> ")
		prompt, err := readPrompt(ctx, scanner)
		if err == io.EOF || err == context.Canceled {
			fmt.Fprintln(output)
			return nil
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(prompt) == "" {
			continue
		}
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
		if _, err := fmt.Fprintln(output, "Agent>", answer); err != nil {
			return err
		}
	}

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
