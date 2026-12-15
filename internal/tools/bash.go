package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gcoder/internal/permissions"
)

func (tools Registry) bash(ctx context.Context, arguments string) (string, error) {
	if tools.Shell.Path == "" {
		return "", errors.New("no shell available")
	}
	var args struct {
		Command   string
		Timeout   *int
		Operation string
	}
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Operation != "" && args.Operation != "run" {
		return "", errors.New("only foreground operation run is supported")
	}
	if strings.TrimSpace(args.Command) == "" || len(args.Command) > 8192 {
		return "", errors.New("command must be nonempty and at most 8192 bytes")
	}
	timeout := tools.Timeout
	if args.Timeout != nil {
		if *args.Timeout < 1 || *args.Timeout > int(tools.Timeout/time.Second) {
			return "", fmt.Errorf("timeout must be 1 to %d seconds", tools.Timeout/time.Second)
		}
		timeout = time.Duration(*args.Timeout) * time.Second
	}
	if tools.Clean != nil && tools.Clean(args.Command) != args.Command {
		return "", errors.New("refusing command containing possible credentials")
	}
	if tools.Live != nil {
		tools.Live(fmt.Sprintf("%q\n", args.Command))
	}
	switch permissions.Check(args.Command, tools.AllowedCommands) {
	case permissions.Deny:
		return "", errors.New("command blocked by shell policy")
	case permissions.Ask:
		if tools.Confirm == nil {
			return "", errors.New("command requires approval; no prompt in headless mode")
		}
		approved, err := tools.Confirm(ctx, args.Command)
		if err != nil {
			return "", err
		}
		if !approved {
			return "", errors.New("user declined command; do not retry it")
		}
	}
	output, err := tools.Shell.Run(ctx, tools.Root.Name(), args.Command, timeout, tools.Clean, tools.Live)
	if err != nil {
		return output, err
	}
	return "exit status 0\n" + output, nil
}
