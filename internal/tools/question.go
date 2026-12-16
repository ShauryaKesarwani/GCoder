package tools

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Question struct {
	Prompt      string
	Options     []string
	Recommended int // one-based, as shown in the terminal
}

const Delegate = "Decide for me on this question"

func (tools Registry) question(ctx context.Context, arguments string) (string, error) {
	if tools.Ask == nil {
		return "", errors.New("questions unavailable; report any blocker")
	}
	var q Question
	if err := decodeArguments(arguments, &q); err != nil {
		return "", err
	}
	valid := func(text string, limit int) bool {
		return strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= limit &&
			strings.IndexFunc(text, unicode.IsControl) < 0 && (tools.Clean == nil || tools.Clean(text) == text)
	}
	if !valid(q.Prompt, 400) || len(q.Options) < 2 || len(q.Options) > 5 || q.Recommended < 1 || q.Recommended > len(q.Options) {
		return "", errors.New("provide a short question, 2–5 options and a valid recommended index")
	}
	seen := map[string]bool{strings.ToLower(Delegate): true}
	for _, option := range q.Options {
		key := strings.ToLower(strings.TrimSpace(option))
		if !valid(option, 180) || seen[key] {
			return "", errors.New("use distinct single-line options of 1–180 characters without secrets; omit 'Decide for me' (added automatically)")
		}
		seen[key] = true
	}
	q.Options = append(q.Options, Delegate)
	return tools.Ask(ctx, q)
}
