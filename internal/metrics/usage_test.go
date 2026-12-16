package metrics

import (
	"encoding/json"
	"gcoder/internal/provider/deepseek"
	"testing"
)

func TestUsageVariants(t *testing.T) {
	var totals Totals
	for _, raw := range []string{
		`{"reasoning_tokens":42,"cost_usd":0.001}`,
		`{"reasoning_tokens":99,"completion_tokens_details":{"reasoning_tokens":8},"cost_usd":"0.002"}`,
		`{"completion_tokens_details":{"reasoning_tokens":0}}`,
	} {
		var u deepseek.Usage
		if err := json.Unmarshal([]byte(raw), &u); err != nil {
			t.Fatal(err)
		}
		if totals.Add(u, 125) != 125 {
			t.Fatal("reported cost changed reservation")
		}
	}
	if totals.Reasoning != 50 || totals.MissingReasoning || totals.ProviderCostReports != 2 || totals.ProviderCostUSD != 0.003 {
		t.Fatal(totals)
	}
}
