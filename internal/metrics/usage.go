package metrics

import (
	"math"
	"strconv"
	"strings"

	"gcoder/internal/provider/deepseek"
)

// Peak Flash prices in billionths of a USD per token, checked 2026-12-15.
const (
	HitPrice    = 6
	MissPrice   = 300
	OutputPrice = 1200
	Context     = 1_000_000
	Dollar      = 1_000_000_000
)

type Totals struct {
	Prompt, Output, Reasoning                     int64
	Hit, Miss                                     int64
	MissingCache, MissingTokens, MissingReasoning bool
	CacheRate                                     *float64
	ProviderCostUSD                               float64
	ProviderCostReports                           int
}

// Add returns the peak cost or the entire reservation when billing is unclear.
func (t *Totals) Add(u deepseek.Usage, reserved int64) int64 {
	valid := func(n *int64) bool { return n != nil && *n >= 0 && *n <= Context }
	// Provider-reported cost is informational; never use it to lower reservations.
	if cost, err := strconv.ParseFloat(strings.Trim(string(u.CostUSD), `"`), 64); err == nil && cost >= 0 && !math.IsInf(t.ProviderCostUSD+cost, 0) {
		t.ProviderCostUSD += cost
		t.ProviderCostReports++
	}
	reasoning := u.Details.Reasoning
	if !valid(reasoning) {
		reasoning = u.Reasoning
	}
	if valid(reasoning) {
		t.Reasoning += *reasoning
	} else {
		t.MissingReasoning = true
	}
	tokens := valid(u.Prompt) && valid(u.Output)
	if tokens {
		t.Prompt += *u.Prompt
		t.Output += *u.Output
	} else {
		t.MissingTokens = true
	}
	// OpenAI Chat Completions reports only the cached subset of prompt tokens.
	if u.Hit == nil && u.Miss == nil && valid(u.Prompt) && valid(u.PromptDetails.Cached) {
		u.Hit = u.PromptDetails.Cached
		miss := *u.Prompt - *u.Hit
		u.Miss = &miss
	}
	cache := valid(u.Hit) && valid(u.Miss) && valid(u.Prompt) && *u.Hit+*u.Miss == *u.Prompt
	if cache {
		t.Hit += *u.Hit
		t.Miss += *u.Miss
	} else {
		t.MissingCache = true
	}
	t.CacheRate = nil
	if !t.MissingCache && t.Hit+t.Miss > 0 {
		rate := float64(t.Hit) / float64(t.Hit+t.Miss)
		t.CacheRate = &rate
	}
	if !tokens {
		return reserved
	}
	input := *u.Prompt * MissPrice
	if cache {
		input = *u.Hit*HitPrice + *u.Miss*MissPrice
	}
	return input + *u.Output*OutputPrice
}
