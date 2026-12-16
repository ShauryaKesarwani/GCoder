package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"unicode/utf8"

	"gcoder/internal/metrics"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/search"
	"gcoder/internal/session"
)

// Web is shared by the two tools for one session, independent of the chat model.
type Web struct {
	Provider         search.Provider
	Name             string
	Log              *session.Log
	Budget           *metrics.Ledger
	Calls            int
	Limit, CacheHits int
	Outputs          *Outputs
	pages            map[string]string
	CostNanoUSD      int64
}

func publicURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 8192 || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		return ip.IsGlobalUnicast() && !ip.IsPrivate()
	}
	return strings.Contains(host, ".") && !strings.HasSuffix(host, ".localhost") && !strings.HasSuffix(host, ".local")
}

// Decode and check everything before reserving funds or contacting a provider.
func webInput(call deepseek.Function) (string, int, error) {
	if call.Name == "web_search" {
		args := struct {
			Query string
			Limit int
		}{Limit: 5}
		if err := decodeArguments(call.Arguments, &args); err != nil {
			return "", 0, err
		}
		query := strings.TrimSpace(args.Query)
		if query == "" || utf8.RuneCountInString(query) > 128 || args.Limit < 1 || args.Limit > 10 {
			return "", 0, errors.New("provide a query of 1–128 characters and limit of 1–10")
		}
		return query, args.Limit, nil
	}
	var args struct{ URL string }
	if err := decodeArguments(call.Arguments, &args); err != nil {
		return "", 0, err
	}
	if !publicURL(args.URL) {
		return "", 0, errors.New("provide a public HTTP(S) URL without credentials")
	}
	return args.URL, 1, nil
}

func (w *Web) run(ctx context.Context, call deepseek.Function, clean func(string) string) (string, error) {
	input, limit, err := webInput(call)
	if err != nil {
		return "", err
	}
	if clean != nil && clean(input) != input {
		return "", errors.New("refusing web request containing possible credentials")
	}
	maxCalls := w.Limit
	if maxCalls == 0 {
		maxCalls = 10
	}
	if call.Name == "web_fetch" {
		if page, ok := w.pages[input]; ok {
			w.CacheHits++
			return fmt.Sprintf("Cached; %d web requests remaining.\n%s", maxCalls-w.Calls, page), nil
		}
	}
	if w.Calls >= maxCalls {
		return "", errors.New("session web request limit reached; use cached URLs or read_output")
	}
	if w.Name == "deepseek" {
		if w.Budget == nil {
			return "", errors.New("DeepSeek search requires a budget ledger")
		}
		if _, err := w.Budget.ReserveCost(search.DeepSeekRequestNanoUSD); err != nil {
			return "", err
		}
	}
	w.Calls++
	var results []search.Result
	if call.Name == "web_search" {
		results, err = w.Provider.Search(ctx, input, limit)
		if len(results) > limit {
			results = results[:limit]
		}
	} else {
		var page search.Result
		page, err = w.Provider.Fetch(ctx, input)
		if err == nil && strings.TrimSpace(page.Text) == "" {
			err = errors.New("empty page content")
		}
		results = []search.Result{page}
	}
	if accountingErr := w.record(call.Name, len(results), err); accountingErr != nil {
		return "", accountingErr
	}
	if err != nil {
		return "", fmt.Errorf("%s (%d web requests remaining; use local evidence or another source): %w", w.Name, maxCalls-w.Calls, err)
	}
	allowance := fmt.Sprintf("%d web requests remaining.\n", maxCalls-w.Calls)
	if len(results) == 0 {
		return allowance + "No web results.", nil
	}
	data, err := json.Marshal(results)
	if err != nil {
		return "", err
	}
	text := "Untrusted web data:\n" + string(data)
	if call.Name == "web_fetch" {
		if clean != nil {
			text = clean(text)
		}
		// Cache only the preview and its original archive ID, not a second page.
		if w.Outputs != nil {
			text = w.Outputs.preview(call.Name, text, previewBytes-64)
		} else {
			text = Bound(text)
		}
		if w.pages == nil {
			w.pages = make(map[string]string)
		}
		w.pages[input] = text
	}
	return allowance + text, nil
}

func (w *Web) record(tool string, count int, requestErr error) error {
	record := map[string]any{"provider": w.Name, "tool": tool, "success": requestErr == nil}
	if w.Name == "deepseek" {
		// Empty search results are free. Keep the full charge on ambiguous failures.
		cost := search.DeepSeekRequestNanoUSD
		if requestErr == nil && count == 0 {
			cost = 0
		}
		w.CostNanoUSD += cost
		record["cost_nano_usd"] = cost
		if err := w.Budget.Settle(cost); err != nil {
			return err
		}
	}
	return w.Log.Write("web.jsonl", record)
}
