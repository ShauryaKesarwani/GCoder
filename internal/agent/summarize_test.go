package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gcoder/internal/metrics"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

func TestHybridCompaction(t *testing.T) {
	for _, mode := range []string{"manual", "automatic", "offline", "invalid", "last-call"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req deepseek.Request
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if len(req.Tools) > 0 {
					if req.Messages[0].Content != "fixed" || !strings.Contains(req.Messages[1].Content, "read_output id=1") || req.Messages[len(req.Messages)-1].Content != "continue" {
						t.Error("bad rebuilt context")
					}
					fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"continued"}}],"usage":{"prompt_tokens":90,"completion_tokens":2,"prompt_cache_hit_tokens":10,"prompt_cache_miss_tokens":80}}`)
					return
				}
				if mode == "last-call" || req.MaxTokens <= 512 || req.MaxTokens > 2000 || len(req.Messages) != 2 || strings.Contains(req.Messages[1].Content, "bulk-data") || !strings.Contains(req.Messages[1].Content, "report.txt") {
					t.Error("summary input not pruned")
				}
				if mode == "offline" {
					w.WriteHeader(503)
					return
				}
				finish := "stop"
				if mode == "invalid" {
					finish = "length"
				}
				fmt.Fprintf(w, `{"choices":[{"finish_reason":%q,"message":{"role":"assistant","content":"Keep the database."}}],"usage":{"prompt_tokens":110,"completion_tokens":5,"prompt_cache_hit_tokens":0,"prompt_cache_miss_tokens":110}}`, finish)
			}))
			defer server.Close()
			dir := t.TempDir()
			log, err := session.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			budget, err := metrics.Open(dir, metrics.Dollar)
			if err != nil {
				t.Fatal(err)
			}
			defer budget.Close()
			run := Run{Model: deepseek.Model, Client: deepseek.New(server.URL, ""), Budget: budget, Log: log, MaxTurns: 2, ContextLimit: 16000, Progress: io.Discard, Tools: tools.Registry{Outputs: &tools.Outputs{Dir: log.Dir}}}
			defer run.Tools.Outputs.Close()
			run.stats.CostNanoUSD = new(int64)
			run.request = deepseek.Request{Model: run.Model, MaxTokens: 8192, Tools: run.Tools.Schemas(), Messages: []deepseek.Message{
				{Role: "system", Content: "fixed"}, {Role: "user", Content: "investigate"},
				{Role: "assistant", Calls: []deepseek.Call{{ID: "a", Function: deepseek.Function{Name: "read", Arguments: `{"path":"report.txt"}`}}}},
				{Role: "tool", CallID: "a", Content: strings.Repeat("bulk-data", 460)},
				{Role: "assistant", Content: "report inspected"},
			}}
			if mode == "manual" {
				if _, err := run.Compact(t.Context(), ""); err != nil {
					t.Fatal(err)
				}
			} else {
				run.usedTokens = 15000
			}
			if mode == "last-call" {
				run.MaxTurns = 1
			}
			run.request.Messages = append(run.request.Messages, deepseek.Message{Role: "user", Content: "continue"})
			reply, err := run.callModel(t.Context())
			if err != nil || reply.Content != "continued" || run.stats.Compactions != 1 {
				t.Fatalf("failed to continue: %v", err)
			}
			if strings.Contains(run.request.Messages[1].Content, "Keep the database.") != (mode == "manual" || mode == "automatic") {
				t.Error("wrong fallback")
			}
			usage, err := os.ReadFile(filepath.Join(log.Dir, "usage.jsonl"))
			if err != nil || strings.Contains(string(usage), `"purpose":"compaction"`) != (mode != "last-call") {
				t.Error("missing usage records")
			}
			if mode == "automatic" && (run.stats.Prompt != 200 || run.stats.Hit != 10 || run.stats.Miss != 190 || run.promptCalls != 2) {
				t.Fatal("summary omitted from totals")
			}
			if mode == "offline" && *run.stats.CostNanoUSD < metrics.Context*metrics.MissPrice {
				t.Fatal("lost uncertain spend")
			}
		})
	}
}

func TestFocusedLongCheckpoint(t *testing.T) {
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const focus = "keep migration and test details"
	summary := strings.Repeat("Verified migration. ", 150) + "pending: retry integration tests"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req deepseek.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req.MaxTokens != 8192 || len(req.Messages) != 2 || !strings.Contains(req.Messages[1].Content, focus) || !strings.Contains(req.Messages[1].Content, "last test failed") {
			t.Error("lost focus, evidence, or output allowance")
		}
		fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":%q}}],"usage":{"prompt_tokens":1200,"completion_tokens":620}}`, summary)
	}))
	defer server.Close()
	run := Run{Model: deepseek.Model, Client: deepseek.New(server.URL, ""), MaxTurns: 3, ContextLimit: metrics.Context, Log: log, Progress: io.Discard}
	run.request.Messages = []deepseek.Message{
		{Role: "system", Content: "fixed"},
		{Role: "user", Content: "test migrations"},
		{Role: "assistant", Content: strings.Repeat("report ", 6000) + "last test failed"},
		{Role: "user", Content: "continue"},
	}
	run.usedTokens = 900000
	if _, err := run.requestBody(t.Context()); err != nil || run.stats.Compactions != 0 {
		t.Fatal("compacted too early", err)
	}
	if _, err := run.Compact(t.Context(), focus); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(run.request.Messages[1].Content, summary) || run.stats.Prompts != 0 {
		t.Fatal("clipped summary or counted command as prompt")
	}
	run.request.Messages = append(run.request.Messages, deepseek.Message{Role: "assistant", Content: strings.Repeat("x", 40000)}, deepseek.Message{Role: "user", Content: "again"})
	run.usedTokens = metrics.Context - 16384
	run.promptCalls = run.MaxTurns - 1
	if _, err := run.requestBody(t.Context()); err != nil || run.stats.Compactions != 2 || !strings.Contains(run.request.Messages[1].Content, summary) {
		t.Fatal("reserve trigger or local fallback lost summary", err)
	}
}
