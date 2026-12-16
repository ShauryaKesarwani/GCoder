package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"gcoder/internal/agent"
	"gcoder/internal/tools"
)

// Give the existing terminal and the question callback one line at a time.
// Otherwise one scanner could buffer the other one's answer during a paste.
type lineInput struct{ *bufio.Reader }

func workspaceApproval(ctx context.Context, input io.Reader, output io.Writer) func(string) (bool, error) {
	return func(path string) (bool, error) {
		fmt.Fprintf(output, "Workspace %q does not exist. Create it? [y/N] ", path)
		answer, err := readPrompt(ctx, bufio.NewScanner(input))
		answer = strings.ToLower(strings.TrimSpace(answer))
		return answer == "y" || answer == "yes", err
	}
}

func (in lineInput) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		b, err := in.ReadByte()
		if err != nil {
			return n, err
		}
		p[n] = b
		n++
		if b == '\n' {
			break
		}
	}
	return n, nil
}

func plainChat(ctx context.Context, run *agent.Run, input io.Reader, output io.Writer) error {
	if run.Decisions != "ask" {
		return chat(ctx, run, input, output)
	}
	lines := lineInput{bufio.NewReader(input)}
	answers := bufio.NewScanner(lines)
	run.Tools.Ask = func(ctx context.Context, q tools.Question) (string, error) {
		fmt.Fprintln(output, "\n"+q.Prompt)
		for i, option := range q.Options {
			if i+1 == q.Recommended {
				option += " (recommended)"
			}
			fmt.Fprintf(output, "%d. %s\n", i+1, option)
		}
		for {
			fmt.Fprint(output, "Number or custom answer (no secrets)> ")
			answer, err := readPrompt(ctx, answers)
			if err != nil {
				return "", err
			}
			answer = strings.TrimSpace(answer)
			if number, err := strconv.Atoi(answer); err == nil {
				if number > 0 && number <= len(q.Options) {
					return q.Options[number-1], nil
				}
			} else if answer != "" {
				return answer, nil
			}
		}
	}
	return chat(ctx, run, lines, output)
}
