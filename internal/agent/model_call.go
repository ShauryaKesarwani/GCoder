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

// UsageEvent is a read-only snapshot sent to the terminal after a model response.
type UsageEvent struct {
	Calls                         int
	Prompt, Output                int64
	CacheRate                     *float64
	ContextEstimate, ContextLimit int
}

func (run *Run) emitUsage() {
	if run.OnUsage != nil {
		s := run.stats
		run.OnUsage(UsageEvent{Calls: s.Calls, Prompt: s.Prompt, Output: s.Output, CacheRate: s.CacheRate, ContextEstimate: s.ContextEstimate, ContextLimit: s.ContextLimit})
	}
}

func (run *Run) contextEstimate(bytes, messages, floor int) int {
	return max(bytes-run.schemaBytes/2+32*messages, floor) + min(4096, run.ContextLimit/16)
}

// Fit a reply into the remaining conversation window.
func (run *Run) requestBody(ctx context.Context) ([]byte, error) {
	body, err := json.Marshal(run.request)
	if err != nil {
		return nil, err
	}
	// Tool descriptions are fixed English/JSON, not arbitrary file contents.
	// Estimate two bytes per token there, one elsewhere. Keep actual prior
	// usage as a floor. Billing still reserves the full provider context.
	if run.schemaBytes == 0 {
		schemas, err := json.Marshal(run.request.Tools)
		if err != nil {
			return nil, err
		}
		run.schemaBytes = len(schemas)
	}
	estimate := len(body) - run.schemaBytes/2 + 32*len(run.request.Messages)
	// Reserve Pi's 16K on large models, scaling down for small windows.
	reserve := min(16384, run.ContextLimit*15/100)
	if max(estimate, run.usedTokens) >= run.ContextLimit-reserve {
		if changed, err := run.compact(ctx, len(body), false, ""); err != nil {
			return nil, err
		} else if changed {
			body, err = json.Marshal(run.request)
			if err != nil {
				return nil, err
			}
		}
	}
	run.stats.ContextEstimate = run.contextEstimate(len(body), len(run.request.Messages), run.usedTokens)
	remaining := run.ContextLimit - run.stats.ContextEstimate
	if remaining < 256 {
		return nil, fmt.Errorf("estimated context limit reached (%d tokens); shorten the input or start a fresh session", run.ContextLimit)
	}
	// A short context can still fit another answer, but not a full 8K output.
	// The message prefix stays unchanged; only the response ceiling shrinks.
	if limit := min(8192, remaining); limit != run.request.MaxTokens {
		run.request.MaxTokens = limit
		return json.Marshal(run.request)
	}
	return body, nil
}

func (run *Run) callModel(ctx context.Context) (deepseek.Message, error) {
	body, err := run.requestBody(ctx)
	if err != nil {
		return deepseek.Message{}, err
	}
	return run.send(ctx, body, run.request.MaxTokens, false)
}

// Normal replies and optional summaries share the same accounting path.
// A failed summary returns an empty message; accounting and log errors are fatal.
func (run *Run) send(ctx context.Context, body []byte, maxTokens int, summary bool) (deepseek.Message, error) {
	var empty deepseek.Message
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	purpose := "chat"
	if summary {
		purpose = "compaction"
	}
	if err := run.Log.Write("session.jsonl", map[string]any{"request": json.RawMessage(body), "purpose": purpose}); err != nil {
		return empty, err
	}

	var reserved int64
	if run.Budget != nil {
		var err error
		reserved, err = run.Budget.Reserve(maxTokens)
		if err != nil {
			if summary {
				return empty, nil
			}
			return empty, err
		}
	}
	run.stats.Calls++
	run.promptCalls++
	if summary {
		fmt.Fprintf(run.Progress, "  [%d/%d] summarizing older context\n", run.promptCalls, run.MaxTurns)
	} else {
		fmt.Fprintf(run.Progress, "  [%d/%d] model · context ~%d/%d\n", run.promptCalls, run.MaxTurns, run.stats.ContextEstimate, run.ContextLimit)
	}
	start := time.Now()
	response, raw, callErr := run.Client.Complete(ctx, body)
	elapsed := time.Since(start)

	// Account for a response even if it turns out to be incomplete or invalid.
	if err := run.recordUsage(response, raw, elapsed, reserved, callErr, purpose, maxTokens); err != nil {
		return empty, err
	}
	if ctx.Err() != nil {
		return empty, ctx.Err()
	}
	if callErr != nil {
		if summary {
			return empty, nil
		}
		return empty, callErr
	}
	reply, err := response.Assistant()
	if summary && (err != nil || len(reply.Calls) != 0) {
		return empty, nil
	}
	return reply, err
}

func (run *Run) recordUsage(response deepseek.Response, raw []byte, elapsed time.Duration, reserved int64, callErr error, purpose string, maxTokens int) error {
	effort := run.Effort
	if purpose == "compaction" {
		effort = "none"
	}
	record := map[string]any{
		"endpoint": run.Endpoint, "compactions": run.stats.Compactions,
		"prompt_number": run.stats.Prompts, "call_in_prompt": run.promptCalls,
		"model": run.Model, "thinking": effort, "id": response.ID, "purpose": purpose,
		"latency_ms": elapsed.Milliseconds(), "cost_nano_usd": nil,
	}
	if response.LogID != "" {
		record["respan_log_id"] = response.LogID
	}
	if run.Budget != nil {
		record["reserved_nano_usd"] = reserved
		record["price_nano_usd_per_token"] = map[string]int{
			"hit": metrics.HitPrice, "miss": metrics.MissPrice, "output": metrics.OutputPrice,
		}
	}
	if callErr != nil {
		// A timeout may still have been billed. Charge the entire reservation.
		var settlementError error
		if run.Budget != nil {
			*run.stats.CostNanoUSD += reserved
			settlementError = run.Budget.Settle(reserved)
			record["cost_nano_usd"] = reserved
		}
		run.stats.Add(deepseek.Usage{}, reserved)
		record["error"] = callErr.Error()
		return errors.Join(settlementError, run.Log.Write("usage.jsonl", record))
	}

	run.stats.Turns++
	// The benchmark requires native DeepSeek counters, never inferred misses.
	if run.RequireNativeCache {
		response.Usage.PromptDetails.Cached = nil
	}
	cost := run.stats.Add(response.Usage, reserved)
	run.emitUsage()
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
	record["native_cache"] = response.Usage.Hit != nil && response.Usage.Miss != nil && !thisCall.MissingCache
	record["cache_rate"] = thisCall.CacheRate
	usageError := run.Log.Write("usage.jsonl", record)
	logError := run.Log.Write("session.jsonl", map[string]any{"response": json.RawMessage(raw)})
	if err := errors.Join(settlementError, usageError, logError); err != nil {
		return err
	}
	if thisCall.MissingTokens && run.Budget != nil {
		return errors.New("missing or invalid usage; retained reservation")
	}
	if run.RequireNativeCache && thisCall.MissingCache {
		return errors.New("missing or inconsistent prompt_cache_hit_tokens / prompt_cache_miss_tokens; check Respan pass-through before another run")
	}
	if thisCall.Prompt+thisCall.Output > int64(run.ContextLimit) || thisCall.Output > int64(maxTokens) {
		return errors.New("provider token limits exceeded")
	}
	if purpose == "chat" {
		run.usedTokens = int(thisCall.Prompt + thisCall.Output)
	}
	return nil
}

func (run *Run) warnAboutBudget() error {
	if run.Budget == nil {
		return nil
	}
	percent := run.Budget.Percent()
	if percent >= 90 && run.lastWarning < 90 {
		run.lastWarning = 90
		return run.appendMessage(deepseek.Message{Role: "user", Content: "Budget nearly exhausted. Wrap up now."})
	} else if percent >= 80 && run.lastWarning < 80 {
		run.lastWarning = 80
		return run.appendMessage(deepseek.Message{Role: "user", Content: "Limited budget. Focus on essential verification."})
	}
	return nil
}
