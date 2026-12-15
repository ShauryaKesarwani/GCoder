package parity

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gcoder/internal/agent"
	"gcoder/internal/config"
	"gcoder/internal/metrics"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

// This adapter is only built for the comparison, never for the CLI.
type sdkClient struct {
	client   openai.Client
	previous openai.ChatCompletionMessage
}

func (s *sdkClient) Complete(ctx context.Context, body []byte) (deepseek.Response, []byte, error) {
	var req deepseek.Request
	var out deepseek.Response
	if err := json.Unmarshal(body, &req); err != nil {
		return out, nil, err
	}
	params := openai.ChatCompletionNewParams{
		Model: req.Model, MaxTokens: openai.Int(int64(req.MaxTokens)), ReasoningEffort: shared.ReasoningEffort(req.Effort),
	}
	for _, tool := range req.Tools {
		f := tool.Function
		var schema shared.FunctionParameters
		if err := json.Unmarshal(f.Parameters, &schema); err != nil {
			return out, nil, err
		}
		params.Tools = append(params.Tools, openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
			Name: f.Name, Description: openai.String(f.Description), Parameters: schema,
		}))
	}
	for _, msg := range req.Messages {
		var p openai.ChatCompletionMessageParamUnion
		switch msg.Role {
		case "system":
			p = openai.SystemMessage(msg.Content)
		case "user":
			p = openai.UserMessage(msg.Content)
		case "tool":
			p = openai.ToolMessage(msg.Content, msg.CallID)
		case "assistant":
			p = s.previous.ToParam()
			if msg.Reasoning != nil {
				p.OfAssistant.SetExtraFields(map[string]any{"reasoning_content": *msg.Reasoning})
			}
		}
		params.Messages = append(params.Messages, p)
	}
	res, err := s.client.Chat.Completions.New(ctx, params, option.WithJSONSet("thinking", req.Thinking))
	if err != nil {
		return out, nil, errors.New("SDK call failed; reservation retained")
	}
	if len(res.Choices) == 1 {
		s.previous = res.Choices[0].Message
	}
	raw := []byte(res.RawJSON())
	err = json.Unmarshal(raw, &out)
	return out, raw, err
}

var live = flag.Bool("live-comparison", false, "authorize two runs of at most two Flash calls each")

func TestLoopComparison(t *testing.T) {
	workspace := t.TempDir()
	state := t.TempDir()
	base, key := "", "mock"
	limit := int64(5 * metrics.Dollar)
	httpClient := &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if *live {
		cfg, err := config.Parse([]string{"run", "--workspace", workspace, "--allow-paid", "--prompt", "comparison"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.URL != "https://api.deepseek.com" || cfg.Model != deepseek.Model {
			t.Fatal("live comparison requires official DeepSeek Flash")
		}
		base, key, state, limit = cfg.URL, cfg.Key, cfg.LedgerDir, cfg.Budget
		checkBalance(t, httpClient, base, key)
	} else {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req deepseek.Request
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if len(req.Messages) == 2 {
				io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":"","reasoning_content":"fixture","tool_calls":[{"id":"a","type":"function","function":{"name":"read","arguments":"{\"path\":\"sample.txt\"}"}}]}}],"usage":{"prompt_tokens":400,"completion_tokens":30,"prompt_cache_hit_tokens":0,"prompt_cache_miss_tokens":400}}`)
				return
			}
			if len(req.Messages) != 4 || req.Messages[2].Reasoning == nil || *req.Messages[2].Reasoning != "fixture" || req.Messages[3].Content != "GCODER-731" {
				t.Error("bad tool replay")
			}
			io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"GCODER-731"}}],"usage":{"prompt_tokens":500,"completion_tokens":10,"prompt_cache_hit_tokens":400,"prompt_cache_miss_tokens":100}}`)
		}))
		defer s.Close()
		base = s.URL
	}
	ledger, err := metrics.Open(state, limit)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	root, err := os.OpenRoot(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	sdk := openai.NewClient(option.WithBaseURL(base), option.WithAPIKey(key), option.WithMaxRetries(0), option.WithHTTPClient(httpClient))
	for i, client := range []agent.Client{deepseek.New(base, key), &sdkClient{client: sdk}} {
		if err := root.WriteFile("sample.txt", []byte("GCODER-731"), 0600); err != nil {
			t.Fatal(err)
		}
		log, err := session.New(state, key)
		if err != nil {
			t.Fatal(err)
		}
		t.Log([]string{"raw", "SDK"}[i], filepath.Base(log.Dir))
		run := agent.Run{Client: client, Tools: tools.Registry{Root: root}, Log: log, Budget: ledger, Progress: os.Stdout, MaxTurns: 2, Effort: "low"}
		answer, err := run.Execute(t.Context(), "Call read on sample.txt exactly once, then reply with just its contents. Do not modify any files.")
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(answer) != "GCODER-731" {
			t.Fatal("unexpected file contents")
		}
		t.Log("verified answer: GCODER-731")
	}
}

func checkBalance(t *testing.T, c *http.Client, base, key string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", base+"/user/balance", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal("balance check failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("balance HTTP %d; no completions sent", resp.StatusCode)
	}
	var b struct {
		Available bool `json:"is_available"`
		Infos     []struct {
			Currency string `json:"currency"`
			Total    string `json:"total_balance"`
		} `json:"balance_infos"`
	}
	if json.NewDecoder(resp.Body).Decode(&b) != nil || !b.Available {
		t.Fatal("balance unavailable")
	}
	for _, info := range b.Infos {
		total, err := strconv.ParseFloat(info.Total, 64)
		if err == nil && info.Currency == "USD" && total >= 1.30 {
			return
		}
	}
	t.Fatal("insufficient verified USD balance for four worst-case reservations")
}
