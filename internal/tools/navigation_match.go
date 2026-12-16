package tools

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

func navigationGlob(pattern string) (func(string) bool, error) {
	if pattern == "" {
		return func(string) bool { return true }, nil
	}
	parts := strings.Split(pattern, "/")
	for _, part := range parts {
		if _, err := path.Match(part, ""); err != nil || part == "" {
			return nil, errors.New("invalid glob pattern")
		}
	}
	if len(parts) == 1 {
		return func(name string) bool {
			ok, _ := path.Match(pattern, path.Base(name))
			return ok
		}, nil
	}
	// Track matching path prefixes rather than recursively backtracking on **.
	return func(name string) bool {
		names := strings.Split(name, "/")
		ok := make([]bool, len(names)+1)
		ok[0] = true
		for _, part := range parts {
			if part == "**" {
				for i := range names {
					ok[i+1] = ok[i+1] || ok[i]
				}
				continue
			}
			for i := len(names) - 1; i >= 0; i-- {
				matches, _ := path.Match(part, names[i])
				ok[i+1] = ok[i] && matches
			}
			ok[0] = false
		}
		return ok[len(names)]
	}, nil
}

type grepArgs struct {
	navigationArgs
	Pattern, Glob       string
	IgnoreCase, Literal bool
	Context             int
}

type lineSearch struct {
	re      *regexp.Regexp
	context int
}

func (args grepArgs) compile() (*lineSearch, error) {
	if args.Pattern == "" {
		return nil, errors.New("grep requires a nonempty pattern")
	}
	if args.Context < 0 || args.Context > 20 {
		return nil, errors.New("context must be between 0 and 20")
	}
	pattern := args.Pattern
	if args.Literal {
		pattern = regexp.QuoteMeta(pattern)
	}
	if args.IgnoreCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	return &lineSearch{re, args.Context}, nil
}

func (search *lineSearch) lines(ctx context.Context, name, text string, out *navigationOutput) error {
	if text == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	next, through := 0, -1
	for i, line := range lines {
		if err := ctx.Err(); err != nil {
			return err
		}
		match := search.re.MatchString(strings.TrimSuffix(line, "\r"))
		if match {
			next = max(next, i-search.context)
			through = i + search.context
		}
		if i > through {
			continue
		}
		for ; next <= i; next++ {
			isMatch := next == i && match
			sep := "-"
			if isMatch {
				sep = ":"
			}
			row := fmt.Sprintf("%s%s%d%s %s", name, sep, next+1, sep, strings.TrimSuffix(lines[next], "\r"))
			if err := out.add(row, isMatch); err != nil {
				return err
			}
		}
	}
	return nil
}
