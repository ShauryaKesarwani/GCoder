package deepseek

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFailure(t *testing.T) {
	for _, status := range []int{200, 307, 429, 503} {
		calls := 0
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.Header.Get("Authorization") != "Bearer secret" {
				t.Error("missing auth")
			}
			w.Header().Set("Location", "/redirect")
			w.WriteHeader(status)
			w.Write([]byte("secret"))
		}))
		c := New(s.URL, "secret")
		_, _, err := c.Complete(t.Context(), []byte("{}"))
		s.Close()
		if err == nil || strings.Contains(err.Error(), "secret") || calls != 1 {
			t.Fatalf("status %d: %v, calls %d", status, err, calls)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, _, err = c.Complete(ctx, nil); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func TestRejectIncomplete(t *testing.T) {
	for _, finish := range []string{"length", "stop", "tool_calls", "content_filter"} {
		r := Response{Choices: []Choice{{Finish: finish, Message: Message{Role: "assistant"}}}}
		if _, err := r.Assistant(); err == nil {
			t.Fatal(finish)
		}
	}
}

func TestGatewayThinking(t *testing.T) {
	for _, mode := range []string{"auto", "none", "low", "high", "max"} {
		req, err := NewRequest("deepseek/deepseek-flash", mode, 512)
		if err != nil {
			t.Fatal(err)
		}
		want := mode
		if mode == "none" || mode == "auto" {
			want = ""
		}
		if req.Effort != want || (req.Thinking.Type == "disabled") != (mode == "none") {
			t.Fatalf("bad gateway options for %s", mode)
		}
	}
}
