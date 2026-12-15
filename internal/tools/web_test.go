package tools

import (
	"strings"
	"testing"

	"gcoder/internal/metrics"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/search"
)

func TestWebInput(t *testing.T) {
	for _, args := range []string{
		`{"url":"http://localhost:8000"}`, `{"url":"http://[::1]"}`,
		`{"url":"http://169.254.169.254/"}`, `{"url":"https://user:pass@example.org"}`,
		`{"url":"file:///etc/hosts"}`, `{"url":"https://example.org","headers":{}}`,
	} {
		if _, _, err := webInput(deepseek.Function{Name: "web_fetch", Arguments: args}); err == nil {
			t.Error(args)
		}
	}
	for _, args := range []string{`{"query":" "}`, `{"query":"rust","limit":11}`, `{"query":"` + strings.Repeat("文", 129) + `"}`} {
		if _, _, err := webInput(deepseek.Function{Name: "web_search", Arguments: args}); err == nil {
			t.Error(args)
		}
	}
}

func TestWebBudgetStopsBeforeNetwork(t *testing.T) {
	ledger, err := metrics.Open(t.TempDir(), search.DeepSeekRequestNanoUSD)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	web := Web{Name: "deepseek", Budget: ledger}
	_, err = web.run(t.Context(), deepseek.Function{Name: "web_search", Arguments: `{"query":"loco"}`}, nil)
	if err == nil || !strings.Contains(err.Error(), "budget ceiling") || web.Calls != 0 {
		t.Fatalf("calls=%d error=%v", web.Calls, err)
	}
}
