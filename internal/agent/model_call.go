package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gcoder/internal/metrics"
	"gcoder/internal/provider/deepseek"
)

// One turn = one model response. Only this method sends a request.
func (run *Run) callModel(ctx context.Context) (deepseek.Message, error) {
	var empty deepseek.Message
	body, err := json.Marshal(run.request)
	if err != nil {
		return empty, err
	}
	// Estimate one token per encoded byte plus message framing. Billing uses
	// a separate full-context reservation, not this local estimate.
	run.stats.ContextEstimate = len(body) + 32*len(run.request.Messages) + 4096
	if run.stats.ContextEstimate+run.request.MaxTokens > metrics.Context {
		return empty, errors.New("estimated context limit reached")
	}
	if err := run.Log.Write("session.jsonl", map[string]any{"request": json.RawMessage(body)}); err != nil {
		return empty, err
	}

	var reserved int64
	if run.Budget != nil {
		reserved, err = run.Budget.Reserve(run.request.MaxTokens)
		if err != nil {
			return empty, err
		}
	}
	run.stats.Calls++
	fmt.Fprintf(run.Progress, "model call %d/%d\n", run.stats.Calls, run.MaxTurns)
	start := time.Now()
	response, raw, callErr := run.Client.Complete(ctx, body)
	elapsed := time.Since(start)

	// Account for a response even if it turns out to be incomplete or invalid.
	if err := run.recordUsage(response, raw, elapsed, reserved, callErr); err != nil {
		return empty, err
	}
	return response.Assistant()
}

func (run *Run) recordUsage(response deepseek.Response, raw []byte, elapsed time.Duration, reserved int64, callErr error) error {
	record := map[string]any{
		"model": run.Model, "thinking": run.Effort, "id": response.ID,
		"latency_ms": elapsed.Milliseconds(), "cost_nano_usd": nil,
	}
	if run.Budget != nil {
		record["reserved_nano_usd"] = reserved
		record["price_nano_usd_per_token"] = map[string]int{
			"hit": metrics.HitPrice, "miss": metrics.MissPrice, "output": metrics.OutputPrice,
		}
	}
	if callErr != nil {
		// A timeout may still have been billed. Leave the reservation in place.
		if run.Budget != nil {
			*run.stats.CostNanoUSD += reserved
		}
		run.stats.Add(deepseek.Usage{}, reserved)
		record["error"] = callErr.Error()
		return errors.Join(callErr, run.Log.Write("usage.jsonl", record))
	}

	run.stats.Turns++
	cost := run.stats.Add(response.Usage, reserved)
	var settlementError error
	if run.Budget != nil {
		*run.stats.CostNanoUSD += cost
		record["cost_nano_usd"] = cost
		settlementError = run.Budget.Settle(cost)
	}
	var thisCall metrics.Totals
	thisCall.Add(response.Usage, reserved)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	record["usage"] = fields["usage"]
	record["cache_rate"] = thisCall.CacheRate
	usageError := run.Log.Write("usage.jsonl", record)
	logError := run.Log.Write("session.jsonl", map[string]any{"response": json.RawMessage(raw)})
	if err := errors.Join(settlementError, usageError, logError); err != nil {
		return err
	}
	if thisCall.MissingTokens && run.Budget != nil {
		return errors.New("missing or invalid usage; retained reservation")
	}
	if thisCall.Prompt+thisCall.Output > metrics.Context || thisCall.Output > int64(run.request.MaxTokens) {
		return errors.New("provider token limits exceeded")
	}
	return nil
}

func (run *Run) warnAboutBudget() {
	if run.Budget == nil {
		return
	}
	percent := run.Budget.Percent()
	if percent >= 90 && run.lastWarning < 90 {
		run.appendMessage(deepseek.Message{Role: "user", Content: "Budget nearly exhausted. Wrap up now."})
		run.lastWarning = 90
	} else if percent >= 80 && run.lastWarning < 80 {
		run.appendMessage(deepseek.Message{Role: "user", Content: "Limited budget. Focus on essential verification."})
		run.lastWarning = 80
	}
}
