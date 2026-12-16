package config

import (
	"os"
	"strings"
	"testing"
)

func TestAutoSearch(t *testing.T) {
	for _, tc := range []struct{ firecrawl, dedicated, want, key string }{
		{"fire", "direct", "firecrawl", "fire"},
		{"", "direct", "deepseek", "direct"},
		{"", "", "keyless", ""},
	} {
		cfg := Config{URL: RespanGateway, Key: "model"}
		if err := cfg.configureSearch("auto", tc.firecrawl, tc.dedicated, "legacy-model"); err != nil || cfg.SearchProvider != tc.want || cfg.SearchKey != tc.key {
			t.Fatalf("wrong auto selection: %s, %v", cfg.SearchProvider, err)
		}
	}
}

func TestSearchSwitch(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("MODEL_BASE_URL", "https://freeinference.org/v1")
	t.Setenv("MODEL_API_KEY", "model-only")
	t.Setenv("DEEPSEEK_API_KEY", "")
	t.Setenv("FIRECRAWL_API_KEY", "firecrawl-only")
	t.Setenv("DEEPSEEK_SEARCH_API_KEY", "")
	t.Setenv("STATE_DIR", t.TempDir())
	t.Setenv("SEARCH_PROVIDER", "off")
	if err := os.Unsetenv("SEARCH_PROVIDER"); err != nil {
		t.Fatal(err)
	}
	args := []string{"run", "--env-file", ".env", "--allow-paid", "--prompt", "test"}
	for _, provider := range []string{"firecrawl", "deepseek", "off", "unknown"} {
		if err := os.WriteFile(".env", []byte("SEARCH_PROVIDER="+provider), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Parse(args, nil)
		switch provider {
		case "deepseek":
			if err == nil {
				t.Fatal("reused a third-party model key")
			}
			t.Setenv("DEEPSEEK_SEARCH_API_KEY", "search-only")
			cfg, err = Parse(args, nil)
			if cfg.SearchKey != "search-only" {
				t.Fatal("wrong search key")
			}
		case "firecrawl":
			if cfg.SearchKey != "firecrawl-only" {
				t.Fatal("wrong Firecrawl key")
			}
		case "off":
			if cfg.SearchProvider != "" || cfg.SearchKey != "" {
				t.Fatal("web still enabled")
			}
		case "unknown":
			if err == nil {
				t.Fatal("unknown provider accepted")
			}
			continue
		}
		if err != nil || cfg.Key != "model-only" {
			t.Fatalf("model configuration changed: %v", err)
		}
	}
}

func TestSearchCredentials(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("STATE_DIR", t.TempDir())
	t.Setenv("FIRECRAWL_API_KEY", " ")
	args := []string{"run", "--allow-paid", "--prompt", "test"}
	for _, tc := range []struct {
		name, base, provider, modelKey, deepseekKey, dedicated, want, problem string
	}{
		{"absent", endpoint, "deepseek", "", "shared", "", "shared", ""},
		{"blank", endpoint, "deepseek", "model", "shared", "  ", "shared", ""},
		{"gateway", "https://example.org", "deepseek", "gateway", "shared", "", "shared", ""},
		{"override", endpoint, "deepseek", "", "shared", "dedicated", "dedicated", ""},
		{"missing search", endpoint, "deepseek", "model", "", "", "", "DEEPSEEK_SEARCH_API_KEY or DEEPSEEK_API_KEY"},
		{"gateway isolation", "https://example.org", "deepseek", "", "gateway", "", "", "separate DeepSeek key"},
		{"missing firecrawl", endpoint, "firecrawl", "", "shared", "", "", "FIRECRAWL_API_KEY"},
		{"missing model", endpoint, "off", "", "", "", "", "MODEL_API_KEY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MODEL_BASE_URL", tc.base)
			t.Setenv("SEARCH_PROVIDER", tc.provider)
			t.Setenv("MODEL_API_KEY", tc.modelKey)
			t.Setenv("DEEPSEEK_API_KEY", tc.deepseekKey)
			t.Setenv("DEEPSEEK_SEARCH_API_KEY", tc.dedicated)
			if tc.name == "absent" {
				if err := os.Unsetenv("DEEPSEEK_SEARCH_API_KEY"); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := Parse(args, nil)
			if tc.problem != "" {
				if err == nil || !strings.Contains(err.Error(), tc.problem) {
					t.Fatalf("expected %q, got %v", tc.problem, err)
				}
				return
			}
			if err != nil || cfg.SearchKey != tc.want {
				t.Fatalf("incorrect search key selection: %v", err)
			}
		})
	}
}
