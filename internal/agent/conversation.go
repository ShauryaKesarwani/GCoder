package agent

import (
	"context"
	"io"
	"slices"
	"time"

	"gcoder/internal/metrics"
	"gcoder/internal/process"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

// Client is the one operation the agent needs from an HTTP client.
// It returns both the decoded response and the original JSON for the usage log.
type Client interface {
	Complete(context.Context, []byte) (deepseek.Response, []byte, error)
}

// CycleThinking is called by an idle interactive terminal. Change only the
// provider options; the system message, tools and conversation stay identical.
func (run *Run) CycleThinking() {
	modes := []string{"auto", "low", "high"}
	switch {
	case deepseek.IsFlash(run.Model) || run.Model == "deepseek/deepseek-flash":
		modes = []string{"auto", "none", "low", "high", "max"}
	case run.Model == "gpt-4o" || run.Model == "gpt-4o-mini":
		return
	}
	effort := modes[(slices.Index(modes, run.Effort)+1)%len(modes)]
	options, err := deepseek.NewRequest(run.Model, effort, run.request.MaxTokens)
	if err == nil {
		run.Effort = effort
		run.request.Thinking, run.request.Effort = options.Thinking, options.Effort
	}
}

// A Run owns one conversation. Like a Python object's self, the receiver
// named "run" gives its methods access to the same history and counters.
type Run struct {
	// Set by the CLI before the first question.
	Model              string
	Effort             string
	MaxTurns           int
	ContextLimit       int
	Client             Client
	Tools              tools.Registry
	Log                *session.Log
	Budget             *metrics.Ledger // nil when the provider's prices are unknown
	Progress           io.Writer
	Decisions          string
	OnUsage            func(UsageEvent)
	Endpoint           string
	RequireNativeCache bool
	EnableRevert       bool

	// Private state shared by all questions in this conversation.
	request       deepseek.Request
	started       time.Time
	stats         summary
	repeats       guard
	lastWarning   int64
	promptCalls   int
	promptLimited bool
	schemaBytes   int
	usedTokens    int
	recentActions []string
	lastSummary   string
	hasCheckpoint bool
	historyLen    int
	turns         []turnBoundary
}

// Start freezes the system instructions and tool list once for prompt caching.
func (run *Run) Start() error {
	if run.Model == "" {
		run.Model = deepseek.Model
	}
	if run.ContextLimit == 0 {
		run.ContextLimit = metrics.Context
	}
	request, err := deepseek.NewRequest(run.Model, run.Effort, 8192)
	if err != nil {
		return err
	}
	// Background processes belong to the conversation, not an individual turn.
	run.Tools.Jobs = &process.Jobs{}
	run.Tools.Approvals = &tools.ApprovalStats{}
	run.stats.ShellApprovals = run.Tools.Approvals
	run.Tools.Todos = &tools.Todos{}
	run.Tools.Outputs = &tools.Outputs{Dir: run.Log.Dir}
	if web := run.Tools.Web; web != nil {
		web.Outputs = run.Tools.Outputs
	}
	run.Tools.Shell.CaptureBytes = 1 << 20
	run.Tools.Guidance, err = tools.NewGuidance(run.Tools.Root)
	if err != nil {
		return err
	}
	if run.Decisions != "ask" {
		run.Tools.Ask = nil
	}
	request.Tools = run.Tools.Schemas()
	system := systemPrompt(run.Tools.Root.Name(), run.Tools.Shell)
	if run.Tools.Shell.Toolchain != "" {
		system.Content += "\nWindows build environment: " + run.Log.Clean(run.Tools.Shell.Toolchain)
	}
	if run.Tools.Ask != nil {
		system.Content += `
Interactive decisions: whenever you need the user to choose, call the question tool instead of ending with a prose question or numbered menu. This includes prerequisite setup (e.g. verify first, prepare installation, or defer), implementation alternatives and explicit requests for options. Give a recommendation and wait for the result before dependent actions. If delegated, choose a reversible default. A decision is not shell permission: installation commands still require separate approval. Never treat an inspection-only request as permission to install.`
	} else {
		system.Content += "\nFor implementation requests, work autonomously through tests, repairs and verification. Choose reversible defaults within scope; do not pause for routine decisions. If blocked by missing authorization or essential information, complete independent work and report the exact blocker."
	}
	if guidance := run.Tools.Guidance.Prompt(); guidance != "" {
		system.Content += "\n\n" + run.Log.Clean(guidance)
	}
	run.request = request
	run.started = time.Now()
	run.stats.Model = run.Model
	run.stats.Endpoint = run.Endpoint
	run.stats.ContextLimit = run.ContextLimit
	run.stats.Workspace = run.Tools.Root.Name()
	run.stats.Started = run.started.UTC().Format(time.RFC3339)
	if run.Budget != nil {
		run.stats.CostNanoUSD = new(int64)
	}
	return run.appendMessage(system)
}

// Execute is the one-question version used by scripts and experiments.
func (run *Run) Execute(ctx context.Context, prompt string) (string, error) {
	if err := run.Start(); err != nil {
		return "", err
	}
	answer, err := run.Ask(ctx, prompt)
	return answer, run.Finish(err)
}
