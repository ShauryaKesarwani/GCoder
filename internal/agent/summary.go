package agent

import (
	"errors"
	"fmt"
	"io"
	"time"

	"gcoder/internal/metrics"
	"gcoder/internal/tools"
)

// One summary per session, even when the user asks several questions.
type summary struct {
	metrics.Totals
	ShellApprovals                         *tools.ApprovalStats
	Endpoint                               string
	Compactions                            int
	Model                                  string
	Workspace, Started                     string
	Prompts, PromptLimits                  int
	TodosTotal, TodosCompleted             int
	Calls, Turns, ToolSuccess, ToolFailure int
	ElapsedMS                              int64
	CostNanoUSD                            *int64
	WebProvider                            string `json:",omitempty"`
	WebCalls                               int    `json:",omitempty"`
	WebCacheHits                           int    `json:",omitempty"`
	WebCostNanoUSD                         *int64 `json:",omitempty"`
	ContextEstimate, ContextLimit          int
	Termination                            string
}

func (run *Run) Finish(reason error) error {
	// Both one-shot and interactive sessions finish here, including on errors.
	run.Tools.Jobs.StopAll()
	if web := run.Tools.Web; web != nil {
		run.stats.WebProvider, run.stats.WebCalls = web.Name, web.Calls
		run.stats.WebCacheHits = web.CacheHits
		if web.Name == "deepseek" {
			run.stats.WebCostNanoUSD = &web.CostNanoUSD
			if run.stats.CostNanoUSD != nil {
				*run.stats.CostNanoUSD += web.CostNanoUSD
			}
		}
	}
	run.stats.ElapsedMS = time.Since(run.started).Milliseconds()
	run.stats.Termination = "model completed; not independently verified"
	if run.stats.Turns == 0 {
		run.stats.Termination = "no prompts submitted"
	} else if run.promptLimited {
		run.stats.Termination = ErrTurnLimit.Error()
	}
	if reason != nil {
		run.stats.Termination = reason.Error()
	}
	run.stats.print(run.Progress)
	return errors.Join(reason, run.Log.Write("summary.json", run.stats), run.Tools.Outputs.Close())
}

func (stats summary) print(output io.Writer) {
	cache := "unknown"
	if stats.CacheRate != nil {
		cache = fmt.Sprintf("%.2f%%", *stats.CacheRate*100)
	}
	tokens := fmt.Sprintf("%d input, %d output", stats.Prompt, stats.Output)
	if stats.MissingTokens {
		tokens = "incomplete usage"
	}
	cost := "cost unknown"
	if stats.CostNanoUSD != nil {
		cost = fmt.Sprintf("accounted $%.9f", float64(*stats.CostNanoUSD)/metrics.Dollar)
	}
	if stats.Compactions > 0 {
		fmt.Fprintf(output, "%d context compactions\n", stats.Compactions)
	}
	fmt.Fprintf(output, "%d prompts, %d calls, %d replies, %s, cache %s, %d tools ok/%d failed, %s, %d ms\n",
		stats.Prompts, stats.Calls, stats.Turns, tokens, cache, stats.ToolSuccess, stats.ToolFailure, cost, stats.ElapsedMS)
}
