package config

import (
	"os"
	"testing"
)

func TestSearchSwitch(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("MODEL_BASE_URL", "https://freeinference.org/v1")
	t.Setenv("MODEL_API_KEY", "model-only")
	t.Setenv("FIRECRAWL_API_KEY", "firecrawl-only")
	t.Setenv("DEEPSEEK_SEARCH_API_KEY", "")
	t.Setenv("STATE_DIR", t.TempDir())
	t.Setenv("SEARCH_PROVIDER", "off")
	if err := os.Unsetenv("SEARCH_PROVIDER"); err != nil {
		t.Fatal(err)
	}
	args := []string{"run", "--allow-paid", "--prompt", "test"}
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
