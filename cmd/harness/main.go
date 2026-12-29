package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"gcoder/internal/agent"
	"gcoder/internal/config"
	"gcoder/internal/mcp"
	"gcoder/internal/metrics"
	"gcoder/internal/process"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/search"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

func main() {
	// Let session cleanup run on Ctrl+C, terminal hangup or termination.
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGPIPE)
	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	cancel()
	if errors.Is(err, context.Canceled) {
		os.Exit(130)
	}
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Both the terminal and one-shot CLI use the same workspace, client and loop.
func run(ctx context.Context, args []string, input io.Reader, output, progress io.Writer) (err error) {
	settings, err := config.ParseWithSetup(args, input, workspaceApproval(ctx, input, output))
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(settings.Workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	var ledger *metrics.Ledger
	if settings.FlashPricing || settings.SearchProvider == "deepseek" {
		ledger, err = metrics.Open(settings.LedgerDir, settings.Budget)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, ledger.Close()) }()
	}
	if !settings.FlashPricing {
		fmt.Fprintln(progress, "Custom endpoint/model: cost unknown; Flash budget limit inactive.")
	}
	log, err := session.New(settings.State, settings.Redactions...)
	if err != nil {
		return err
	}
	fmt.Fprintln(progress, "model:", settings.Model, "session:", log.Dir)
	shell := process.Detect()
	if shell.Toolchain != "" {
		fmt.Fprintln(progress, log.Clean(shell.Toolchain))
	}
	if advice := shell.GitAdvice(); advice != "" {
		fmt.Fprintln(progress, advice)
	}
	if shell.Path == "" {
		fmt.Fprintln(progress, "No supported shell found. File tools remain available.")
	} else if shell.Name == "PowerShell" {
		fmt.Fprintln(progress, "Git Bash unavailable; the bash tool will run PowerShell commands.")
	} else {
		fmt.Fprintln(progress, "shell:", shell.Name, "(foreground and background)")
	}
	if shell.Path != "" && !settings.StrictShell {
		fmt.Fprintln(progress, "Project commands can run code automatically. Use --strict-shell for exact approvals.")
	}
	conversation := agent.Run{
		Endpoint:           settings.URL + "/chat/completions",
		RequireNativeCache: settings.Respan,
		Decisions:          settings.Decisions,
		Model:              settings.Model,
		Effort:             settings.Effort,
		MaxTurns:           settings.MaxTurns,
		ContextLimit:       settings.ContextLimit,
		Client:             deepseek.New(settings.URL, settings.Key),
		Tools: tools.Registry{
			Root: root, Shell: shell, Timeout: settings.CommandTimeout,
			AllowedCommands: settings.AllowedCommands,
			StrictShell:     settings.StrictShell,
			Clean:           log.Clean,
			Live:            func(text string) { fmt.Fprint(progress, text) },
		},
		Log:      log,
		Progress: progress,
	}
	if settings.FlashPricing {
		conversation.Budget = ledger
	}
	if settings.SearchProvider != "" {
		provider, err := search.New(settings.SearchProvider, settings.SearchKey)
		if err != nil {
			return err
		}
		conversation.Tools.Web = &tools.Web{Provider: provider, Name: settings.SearchProvider, Budget: ledger, Log: log, Limit: settings.MaxWebRequests}
		fmt.Fprintln(progress, "web:", settings.SearchProvider)
		if settings.SearchProvider == "keyless" {
			fmt.Fprintln(progress, search.KeylessNotice)
		}
	}
	if len(settings.MCPServers) > 0 {
		servers := make([]*mcp.Server, 0, len(settings.MCPServers))
		details := make([]string, 0, len(settings.MCPServers))
		for _, spec := range settings.MCPServers {
			server := mcp.New(mcp.Config{Name: spec.Name, Command: spec.Command, Args: spec.Args, Env: spec.Env, Timeout: settings.MCPTimeout})
			if err := server.Start(ctx); err != nil {
				return err
			}
			defer server.Close()
			servers = append(servers, server)
			fmt.Fprintln(progress, "mcp:", log.Clean(spec.Command))
		}
		set, err := tools.NewMCP(servers)
		if err != nil {
			return err
		}
		conversation.Tools.MCP = set
		for _, server := range servers {
			details = append(details, fmt.Sprintf("%s (%d tools)", server.Name(), len(server.List())))
		}
		fmt.Fprintln(progress, "mcp tools:", log.Clean(strings.Join(details, ", ")))
	}
	if settings.Interactive {
		fmt.Fprintln(progress, "workspace:", settings.Workspace)
		if settings.Paid {
			fmt.Fprintln(progress, "Enter sends your prompt to", log.Clean(settings.URL), "(live API; charges may apply).")
		}
		if settings.UI {
			err = richChat(ctx, &conversation, input, output)
		} else {
			err = plainChat(ctx, &conversation, input, output)
		}
	} else {
		var answer string
		answer, err = conversation.Execute(ctx, settings.Prompt)
		if err == nil {
			_, err = fmt.Fprintln(output, answer)
		}
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		return errors.New(log.Clean(err.Error()))
	}
	return err
}
