package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	url, key string
	http     *http.Client
}

// New creates a client for the whole session. Never forward credentials
// or repeat a potentially billed request by following a redirect.
func New(baseURL, key string) *Client {
	return &Client{
		url: strings.TrimRight(baseURL, "/") + "/chat/completions",
		key: key,
		http: &http.Client{
			Timeout:       5 * time.Minute,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func IsFlash(model string) bool {
	return model == Model || model == "deepseek-v4-flash"
}

func NewRequest(model, effort string, maxTokens int) (Request, error) {
	request := Request{Model: model, MaxTokens: maxTokens}
	if effort == "auto" {
		if !IsFlash(model) {
			return request, nil
		}
		effort = "high"
	}
	switch effort {
	case "none":
		if IsFlash(model) || model == "deepseek/deepseek-flash" {
			request.Thinking.Type = "disabled"
		}
	case "low", "high", "max":
		if IsFlash(model) {
			request.Thinking.Type = "enabled"
		}
		request.Effort = effort
	default:
		return Request{}, errors.New("thinking must be auto, none, low, high or max")
	}
	return request, nil
}

// Complete sends the exact bytes checked by the caller's context and budget guards.
func (client *Client) Complete(ctx context.Context, body []byte) (Response, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.url, bytes.NewReader(body))
	if err != nil {
		return Response{}, nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	if client.key != "" {
		request.Header.Set("Authorization", "Bearer "+client.key)
	}
	response, err := client.http.Do(request)
	if err != nil {
		return Response{}, nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Response{}, nil, fmt.Errorf("chat endpoint returned HTTP %d", response.StatusCode)
	}
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return Response{}, nil, err
	}
	if len(raw) > limit {
		return Response{}, nil, errors.New("chat response too large")
	}
	var decoded Response
	if json.Unmarshal(raw, &decoded) != nil {
		return Response{}, nil, errors.New("invalid chat response JSON")
	}
	decoded.LogID = response.Header.Get("X-Respan-Log-Id")
	return decoded, raw, nil
}

// Assistant rejects truncated replies and invalid tool batches before
// anything is written to the workspace.
func (response Response) Assistant() (Message, error) {
	if len(response.Choices) != 1 {
		return Message{}, errors.New("expected one choice")
	}
	choice := response.Choices[0]
	message := choice.Message
	if message.Role != "assistant" {
		return Message{}, errors.New("expected assistant message")
	}
	switch choice.Finish {
	case "stop":
		if len(message.Calls) != 0 || strings.TrimSpace(message.Content) == "" {
			return Message{}, errors.New("invalid final answer")
		}
	case "tool_calls":
		if len(message.Calls) == 0 {
			return Message{}, errors.New("empty tool batch")
		}
		seen := map[string]bool{}
		for _, call := range message.Calls {
			if call.Type != "function" || call.ID == "" || seen[call.ID] || call.Function.Name == "" {
				return Message{}, errors.New("invalid or duplicate tool call")
			}
			seen[call.ID] = true
		}
	default:
		return Message{}, fmt.Errorf("unexpected finish reason: %q", choice.Finish)
	}
	return message, nil
}
