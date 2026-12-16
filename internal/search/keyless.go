package search

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const KeylessNotice = "Best-effort search via Bing RSS and fetch via Jina Reader. For better results set FIRECRAWL_API_KEY and SEARCH_PROVIDER=firecrawl."

type keyless struct{}

func (keyless) Search(ctx context.Context, query string, limit int) ([]Result, error) {
	data, err := publicGet(ctx, "https://www.bing.com/search?format=rss&q="+url.QueryEscape(query))
	if err != nil {
		return nil, err
	}
	var feed struct {
		Items []struct {
			Title string `xml:"title"`
			Link  string `xml:"link"`
			Text  string `xml:"description"`
		} `xml:"channel>item"`
	}
	if xml.Unmarshal(data, &feed) != nil {
		return nil, errors.New("invalid Bing RSS feed")
	}
	var results []Result
	for _, item := range feed.Items {
		if !strings.HasPrefix(item.Link, "https://") && !strings.HasPrefix(item.Link, "http://") {
			continue
		}
		results = append(results, Result{item.Title, item.Link, item.Text})
		if len(results) == limit {
			break
		}
	}
	return results, nil
}

func (keyless) Fetch(ctx context.Context, rawURL string) (Result, error) {
	data, err := publicGet(ctx, "https://r.jina.ai/"+rawURL)
	if err != nil {
		return Result{}, err
	}
	title, _, _ := strings.Cut(string(data), "\n")
	return Result{strings.TrimPrefix(title, "Title: "), rawURL, string(data)}, nil
}

func publicGet(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("invalid public web request")
	}
	req.Header.Set("User-Agent", "GCoder/1.0")
	c := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		return nil, errors.New("keyless web request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("keyless provider returned HTTP %d", resp.StatusCode)
	}
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if len(data) > limit {
		return nil, errors.New("web response too large")
	}
	return data, err
}
