// Package search translates web tool calls into provider-specific HTTP requests.
package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Both providers return the same fields to the model.
type Result struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Text  string `json:"text"`
}

type Provider interface {
	Search(context.Context, string, int) ([]Result, error)
	Fetch(context.Context, string) (Result, error)
}

type client struct {
	base, key string
}

func New(name, key string) (Provider, error) {
	switch name {
	case "keyless":
		return keyless{}, nil
	case "firecrawl":
		return firecrawl{client{"https://api.firecrawl.dev/v2", key}}, nil
	case "deepseek":
		return deepseek{client{"https://api.deepseek.com/v1/tools", key}}, nil
	default:
		return nil, errors.New("unknown search provider")
	}
}

// Only contact the provider. Never follow a redirect or echo an error body.
func (c client) request(ctx context.Context, path string, input, output any) error {
	method := http.MethodGet
	var body io.Reader
	if input != nil {
		method = http.MethodPost
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	httpClient := http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403, 402:
		return fmt.Errorf("web provider HTTP %d: check credentials or credits; do not retry", resp.StatusCode)
	case 429:
		return errors.New("web provider HTTP 429: rate limited; avoid further calls for now")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("web provider returned HTTP %d", resp.StatusCode)
	}
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if len(data) > limit {
		return errors.New("web response too large")
	}
	if json.Unmarshal(data, output) != nil {
		return errors.New("invalid web response")
	}
	return nil
}
