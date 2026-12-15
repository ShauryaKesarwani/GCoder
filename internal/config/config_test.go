package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestCommandTimeout(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("MODEL_NAME", "deepseek-flash")
	t.Setenv("THINKING", "auto")
	t.Setenv("STATE_DIR", t.TempDir())
	t.Setenv("COMMAND_TIMEOUT", "")
	if err := os.Unsetenv("COMMAND_TIMEOUT"); err != nil {
		t.Fatal(err)
	}
	args := []string{"run", "--base-url", "http://127.0.0.1:8080", "--prompt", "task"}
	cfg, err := Parse(args, nil)
	if err != nil || cfg.CommandTimeout != 10*time.Minute {
		t.Fatalf("default timeout: %v, %v", cfg.CommandTimeout, err)
	}
	t.Setenv("COMMAND_TIMEOUT", "5m")
	cfg, err = Parse(args, nil)
	if err != nil || cfg.CommandTimeout != 5*time.Minute {
		t.Fatalf("environment timeout: %v, %v", cfg.CommandTimeout, err)
	}
	cfg, err = Parse(append(args, "--command-timeout", "30s"), nil)
	if err != nil || cfg.CommandTimeout != 30*time.Second {
		t.Fatalf("flag timeout: %v, %v", cfg.CommandTimeout, err)
	}
}

func TestDefaultWorkspace(t *testing.T) {
	t.Chdir(t.TempDir())
	path, err := workspacePath(DefaultWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+"/existing.txt", []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := workspacePath(DefaultWorkspace); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile("work/existing.txt"); err != nil || string(data) != "keep" {
		t.Fatal("existing file was lost")
	}
	if err := os.Rename("work", "other"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", "work"); err != nil {
		t.Skip(err)
	}
	if _, err := workspacePath(DefaultWorkspace); err == nil {
		t.Fatal("accepted symlink as default workspace")
	}
}

func TestAuthorization(t *testing.T) {
	t.Setenv("MODEL_API_KEY", "")
	t.Setenv("DEEPSEEK_API_KEY", "fake")
	t.Setenv("MODEL_BASE_URL", endpoint)
	for _, extra := range [][]string{
		nil,
		{"--base-url", "http://127.0.0.1.example.org"},
		{"--allow-paid", "--base-url", "https://example.org"}, // cannot redirect a default DeepSeek key
		{"--allow-paid", "--base-url", "http://example.org"},
		{"--allow-paid", "--base-url", "https://user:pass@example.org"},
		{"--allow-paid", "--budget-usd", "5.01"},
		{"--allow-paid", "--model", " "},
	} {
		if _, err := Parse(append([]string{"run", "--prompt", "task"}, extra...), strings.NewReader("")); err == nil {
			t.Fatal(extra)
		}
	}
}

func TestModelSelection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("MODEL_API_KEY", "test-key")
	t.Setenv("MODEL_BASE_URL", endpoint)
	t.Setenv("MODEL_NAME", "deepseek-flash")
	args := []string{"run", "--allow-paid", "--workspace", t.TempDir(), "--prompt", "task"}
	cfg, err := Parse(args, nil)
	if err != nil || !cfg.FlashPricing || cfg.Model != "deepseek-flash" {
		t.Fatalf("official Flash: %v", err)
	}
	t.Setenv("MODEL_BASE_URL", "https://provider.example/v1/")
	t.Setenv("MODEL_NAME", "deepseek-v4-flash")
	cfg, err = Parse(args, nil)
	if err != nil || cfg.FlashPricing || cfg.Model != "deepseek-v4-flash" || cfg.URL != "https://provider.example/v1" {
		t.Fatalf("custom provider: %v", err)
	}
	cfg, err = Parse(append(args, "--model", "org/other:latest"), nil)
	if err != nil || cfg.Model != "org/other:latest" {
		t.Fatalf("model override: %v", err)
	}
}
