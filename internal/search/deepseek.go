package search

import (
	"context"
	"errors"
)

// Standalone Search and Fetch, not the multi-step Chat Completions tools.
type deepseek struct{ client }

// $0.75 per 1,000 successful standalone Search or Fetch requests.
const DeepSeekRequestNanoUSD int64 = 750_000

func (d deepseek) Search(ctx context.Context, query string, count int) ([]Result, error) {
	var response struct {
		Results []struct{ Title, URL, Summary, Snippet string }
	}
	err := d.request(ctx, "/search", map[string]any{"query": query, "count": count, "need_content": false}, &response)
	if err != nil {
		return nil, err
	}
	if response.Results == nil {
		return nil, errors.New("missing DeepSeek results")
	}
	results := make([]Result, 0, count)
	for _, item := range response.Results {
		text := item.Summary
		if text == "" {
			text = item.Snippet
		}
		results = append(results, Result{item.Title, item.URL, text})
	}
	return results, nil
}

func (d deepseek) Fetch(ctx context.Context, url string) (Result, error) {
	var page struct{ Title, Content string }
	err := d.request(ctx, "/fetch", map[string]string{"url": url}, &page)
	return Result{page.Title, url, page.Content}, err
}
