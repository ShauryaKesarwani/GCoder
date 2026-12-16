package search

import (
	"context"
	"errors"
)

type firecrawl struct{ client }

// Refuse when we can't verify available credits. No automatic top-ups.
func (f firecrawl) checkCredits(ctx context.Context, needed int) error {
	var balance struct {
		Success bool
		Data    struct{ RemainingCredits int }
	}
	if err := f.request(ctx, "/team/credit-usage", nil, &balance); err != nil {
		return err
	}
	if !balance.Success || balance.Data.RemainingCredits < needed {
		return errors.New("insufficient or unknown Firecrawl credits")
	}
	return nil
}

func (f firecrawl) Search(ctx context.Context, query string, count int) ([]Result, error) {
	if err := f.checkCredits(ctx, 2); err != nil {
		return nil, err
	}
	var response struct {
		Success bool
		Data    struct {
			Web []struct{ Title, URL, Description string }
		}
	}
	// No scrapeOptions: fetch only pages the model actually needs.
	err := f.request(ctx, "/search", map[string]any{"query": query, "limit": count, "sources": []string{"web"}}, &response)
	if err != nil {
		return nil, err
	}
	if !response.Success || response.Data.Web == nil {
		return nil, errors.New("missing Firecrawl web results")
	}
	results := make([]Result, 0, count)
	for _, item := range response.Data.Web {
		results = append(results, Result{item.Title, item.URL, item.Description})
	}
	return results, nil
}

func (f firecrawl) Fetch(ctx context.Context, url string) (Result, error) {
	if err := f.checkCredits(ctx, 1); err != nil {
		return Result{}, err
	}
	var response struct {
		Success bool
		Data    struct {
			Markdown string
			Metadata struct {
				Title      string
				StatusCode int
			}
		}
	}
	input := map[string]any{
		"url": url, "formats": []string{"markdown"}, "onlyMainContent": true,
		"parsers": []any{map[string]any{"type": "pdf", "mode": "fast", "maxPages": 1}},
	}
	if err := f.request(ctx, "/scrape", input, &response); err != nil {
		return Result{}, err
	}
	if !response.Success || response.Data.Metadata.StatusCode >= 400 {
		return Result{}, errors.New("Firecrawl could not read page; use search excerpts, a different public URL or local documentation instead of repeating this fetch")
	}
	return Result{response.Data.Metadata.Title, url, response.Data.Markdown}, nil
}
