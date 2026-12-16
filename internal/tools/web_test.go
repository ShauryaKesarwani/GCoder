package tools

import (
	"context"
	"strings"
	"testing"

	"gcoder/internal/metrics"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/search"
	"gcoder/internal/session"
)

type fixturePages struct {
	search.Provider
	fetches int
}

func (p *fixturePages) Fetch(_ context.Context, url string) (search.Result, error) {
	p.fetches++
	return search.Result{URL: url, Text: strings.Repeat("a", 9000) + "evidence"}, nil
}

func TestWebCacheAfterQuota(t *testing.T) {
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &fixturePages{}
	w := Web{Provider: p, Limit: 1, Log: log, Outputs: &Outputs{Dir: log.Dir}}
	defer w.Outputs.Close()
	call := deepseek.Function{Name: "web_fetch", Arguments: `{"url":"https://example.org/page"}`}
	for range 2 {
		result, err := w.run(t.Context(), call, log.Clean)
		if err != nil || !strings.Contains(result, "0 web requests remaining") || !strings.Contains(result, "read_output id=1") || len(result) > previewBytes {
			t.Fatal(result, err)
		}
	}
	call.Arguments = `{"url":"https://example.org/other"}`
	if _, err := w.run(t.Context(), call, nil); err == nil || w.CacheHits != 1 || p.fetches != 1 || len(w.Outputs.entries) != 1 {
		t.Fatal(err, w.CacheHits, p.fetches)
	}
}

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
