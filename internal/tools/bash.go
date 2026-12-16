package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gcoder/internal/permissions"
)

type bashArguments struct {
	Operation      string `json:"operation"`
	Command        string `json:"command"`
	Timeout        *int   `json:"timeout"`
	ProcessID      string `json:"process_id"`
	URL            string `json:"url"`
	ExpectedStatus *int   `json:"expected_status"`
}

// Count decisions separately from command outcomes, never logging arguments.
type ApprovalStats struct {
	Automatic, Prompted, Approved, Declined, Blocked, HeadlessRefused int
}

func (tools Registry) bash(ctx context.Context, arguments string) (string, error) {
	if tools.Shell.Path == "" {
		return "", errors.New("no shell available")
	}
	var args bashArguments
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}
	if tools.InspectOnly && args.Operation != "list" && args.Operation != "status" {
		return "", errors.New("read-only request: use native inspection tools or bash list/status; do not repeat earlier work")
	}
	if args.Operation != "wait" && (args.URL != "" || args.ExpectedStatus != nil) {
		return "", errors.New("url and expected_status require operation wait")
	}
	switch args.Operation {
	case "list":
		if args.Command != "" || args.ProcessID != "" || args.Timeout != nil {
			return "", errors.New("list takes only operation")
		}
		if tools.Jobs == nil {
			return "No session jobs.", nil
		}
		return tools.Jobs.List(), nil
	case "wait":
		return tools.waitHTTP(ctx, args)
	case "status", "stop":
		// Only session job IDs are accepted. These operations cannot run code.
		if args.ProcessID == "" || args.Command != "" || args.Timeout != nil {
			return "", errors.New("status and stop require only operation and process_id")
		}
		if tools.Jobs == nil {
			return "", errors.New("no background jobs in this session")
		}
		var result string
		var err error
		if args.Operation == "stop" {
			result, err = tools.Jobs.Stop(args.ProcessID)
		} else {
			result, err = tools.Jobs.Status(args.ProcessID)
		}
		if err == nil && tools.Live != nil {
			tools.Live(Bound(result) + "\n")
		}
		return result, err
	case "", "run", "start":
		return tools.runCommand(ctx, args)
	default:
		return "", errors.New("operation must be run, start, list, wait, status or stop")
	}
}

// Both new commands and servers pass through the same permission checks.
func (tools Registry) runCommand(ctx context.Context, args bashArguments) (string, error) {
	// A stale model-supplied ID cannot select or replace a job. Only
	// status/stop/wait consume IDs; start always allocates a fresh session ID.
	if strings.TrimSpace(args.Command) == "" || len(args.Command) > 8192 {
		return "", errors.New("run/start require command (1–8192 bytes); use status with process_id for existing jobs")
	}
	timeout := tools.Timeout
	if args.Timeout != nil {
		minSeconds := 1
		if args.Operation == "start" {
			minSeconds = 0
		}
		if *args.Timeout < minSeconds || *args.Timeout > int(tools.Timeout/time.Second) {
			return "", fmt.Errorf("timeout must be %d to %d seconds", minSeconds, tools.Timeout/time.Second)
		}
		timeout = time.Duration(*args.Timeout) * time.Second
	}
	if err := tools.authorize(ctx, args); err != nil {
		return "", err
	}
	if args.Operation == "start" {
		if tools.Jobs == nil {
			return "", errors.New("background jobs unavailable")
		}
		id, err := tools.Jobs.Start(ctx, tools.Shell, tools.Root.Name(), args.Command, timeout, tools.Clean)
		if err != nil {
			return "", err
		}
		result := "process_id=" + id + ": started; readiness not verified"
		if tools.Live != nil {
			tools.Live(result + "\n")
		}
		return result, nil
	}
	output, err := tools.Shell.Run(ctx, tools.Root.Name(), args.Command, timeout, tools.Clean, tools.Live)
	if err != nil {
		if strings.Contains(strings.ToLower(output), "not a terminal") {
			err = fmt.Errorf("%w; no interactive stdin: inspect --help for noninteractive flags and existing-directory or repository prompts", err)
		}
		return output, err
	}
	return "exit status 0\n" + output, nil
}

func (tools Registry) authorize(ctx context.Context, args bashArguments) error {
	stats := tools.Approvals
	if stats == nil {
		stats = &ApprovalStats{}
	}
	if tools.Clean != nil && tools.Clean(args.Command) != args.Command {
		stats.Blocked++
		return errors.New("refusing command containing possible credentials")
	}
	label := args.Command
	if args.Operation == "start" {
		label = "background: " + args.Command
		if args.Timeout != nil && *args.Timeout == 0 {
			label = "background until stopped or session ends: " + args.Command
		}
	}
	if tools.Live != nil {
		tools.Live(fmt.Sprintf("%q\n", label))
	}
	decision, reason := permissions.Evaluate(args.Command, tools.AllowedCommands, tools.Shell.Name, tools.StrictShell)
	switch decision {
	case permissions.Allow:
		stats.Automatic++
	case permissions.Deny:
		stats.Blocked++
		return fmt.Errorf("command blocked by shell policy: %s", reason)
	case permissions.Ask:
		if tools.Confirm == nil {
			stats.HeadlessRefused++
			return fmt.Errorf("command requires approval (%s); headless mode needs exact --allow-command at launch", reason)
		}
		stats.Prompted++
		approved, err := tools.Confirm(ctx, label)
		if err != nil {
			return err
		}
		if !approved {
			stats.Declined++
			return errors.New("user declined command; do not retry it")
		}
		stats.Approved++
	}
	return nil
}
