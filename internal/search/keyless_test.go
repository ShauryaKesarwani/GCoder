package search

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKeyless(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "" {
			t.Fatal("sent a credential")
		}
		var body string
		switch r.URL.Host {
		case "www.bing.com":
			if r.URL.Query().Get("q") != "Rust & SQLite" {
				t.Fatal("lost query")
			}
			body = `<rss><channel><item><link>javascript:bad</link></item><item><title>Rust</title><link>https://rust-lang.org/</link><description>A &amp; B</description></item><item><link>https://example.com</link></item></channel></rss>`
		case "r.jina.ai":
			if r.URL.Path != "/https://rust-lang.org/" {
				t.Fatal(r.URL)
			}
			body = "Title: Rust\n\nMarkdown Content:\n# Rust"
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	p, err := New("keyless", "unused-key")
	if err != nil {
		t.Fatal(err)
	}
	items, err := p.Search(t.Context(), "Rust & SQLite", 1)
	if err != nil || len(items) != 1 || items[0].Text != "A & B" {
		t.Fatal(items, err)
	}
	page, err := p.Fetch(t.Context(), items[0].URL)
	if err != nil || page.Title != "Rust" || !strings.Contains(page.Text, "# Rust") {
		t.Fatal(page, err)
	}
}
