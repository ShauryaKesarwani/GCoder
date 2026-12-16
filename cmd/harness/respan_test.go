package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gcoder/internal/config"
	"gcoder/internal/provider/deepseek"
)

type fakeRespan func(*http.Request) (*http.Response, error)

func (f fakeRespan) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRespanRoutesAndNativeCache(t *testing.T) {
	t.Chdir(t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("RESPAN_API_KEY", "gateway-only")
	t.Setenv("MODEL_API_KEY", "different")
	t.Setenv("SEARCH_PROVIDER", "off")
	t.Setenv("STATE_DIR", t.TempDir())
	for _, key := range []string{"MODEL_NAME", "MODEL_BASE_URL"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	for _, base := range []string{config.RespanGateway, config.RespanPassThrough} {
		model := config.RespanModel
		args := []string{"run", "--prompt", "hello", "--allow-paid"}
		if base == config.RespanPassThrough {
			model = deepseek.Model
			args = append(args, "--base-url", base)
		}
		http.DefaultTransport = fakeRespan(func(r *http.Request) (*http.Response, error) {
			var req deepseek.Request
			if json.NewDecoder(r.Body).Decode(&req) != nil || r.URL.String() != base+"/chat/completions" || r.Header.Get("Authorization") != "Bearer gateway-only" || req.Model != model {
				t.Fatal("incorrect Respan request")
			}
			for _, tool := range req.Tools {
				if tool.Function.Name == "question" {
					t.Fatal("headless question")
				}
			}
			cache := `"prompt_cache_hit_tokens":20,"prompt_cache_miss_tokens":80`
			if base == config.RespanGateway {
				cache = `"prompt_tokens_details":{"cached_tokens":20}`
			}
			raw := `{"usage":{"prompt_tokens":100,"completion_tokens":1,` + cache + `},"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}]}`
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
		})
		var progress bytes.Buffer
		err := run(t.Context(), args, nil, io.Discard, &progress)
		if base == config.RespanGateway {
			if err == nil || !strings.Contains(err.Error(), "prompt_cache_hit_tokens") || !strings.Contains(progress.String(), "cache unknown") {
				t.Fatalf("%v %s", err, &progress)
			}
		} else if err != nil || !strings.Contains(progress.String(), "cache 20.00%") {
			t.Fatalf("%v %s", err, &progress)
		}
	}
	if data, err := os.ReadFile(filepath.Join(home, ".gcoder", "respan", "spent")); err != nil || string(data) != "56520" {
		t.Fatalf("unexpected ledger: %s %v", data, err)
	}
}
