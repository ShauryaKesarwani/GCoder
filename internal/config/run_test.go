package config

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"gcoder/internal/metrics"
)

func mockRun(t *testing.T) []string {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, name := range []string{"WORKSPACE", "MAX_TURNS", "MAX_WEB_REQUESTS", "CONTEXT_LIMIT", "MODEL_NAME"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("THINKING", "auto")
	t.Setenv("GCODER_ENV_FILE", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("STATE_DIR", t.TempDir())
	return []string{"run", "--base-url", "http://127.0.0.1:8080", "--prompt", "task"}
}

func TestWebRequestLimit(t *testing.T) {
	args := mockRun(t)
	t.Setenv("MAX_WEB_REQUESTS", "21")
	if cfg, err := Parse(args, nil); err != nil || cfg.MaxWebRequests != 21 {
		t.Fatal(cfg.MaxWebRequests, err)
	}
	if _, err := Parse(append(args, "--max-web-requests", "101"), nil); err == nil {
		t.Fatal("unbounded quota")
	}
}

func TestAutomaticEnvDiscovery(t *testing.T) {
	args := mockRun(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".gcoder")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	global := filepath.Join(dir, ".env")
	if err := os.WriteFile(global, []byte("MAX_TURNS=17\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(args, nil)
	if err != nil || cfg.MaxTurns != 17 {
		t.Fatalf("global config: turns=%d err=%v", cfg.MaxTurns, err)
	}
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".env"), []byte("MAX_TURNS=99\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Parse(append(args, "--workspace", project), nil)
	if err != nil || cfg.MaxTurns != 17 {
		t.Fatalf("target workspace must not select config: %v", err)
	}
	if err := os.WriteFile(".env", []byte("MAX_TURNS=23\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Parse(args, nil)
	if err != nil || cfg.MaxTurns != 23 {
		t.Fatalf("local config: turns=%d err=%v", cfg.MaxTurns, err)
	}
	t.Setenv("MAX_TURNS", "31")
	cfg, err = Parse(args, nil)
	if err != nil || cfg.MaxTurns != 31 {
		t.Fatalf("environment override: turns=%d err=%v", cfg.MaxTurns, err)
	}
}

func TestWorkspaceAndTrustedConfig(t *testing.T) {
	args := mockRun(t)
	project := t.TempDir()
	trusted := filepath.Join(t.TempDir(), "trusted.env")
	if err := os.WriteFile(trusted, []byte("WORKSPACE="+project+"\nMAX_TURNS=7\nCONTEXT_LIMIT=8192\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(args, nil)
	if err != nil || cfg.MaxTurns != 150 || cfg.ContextLimit != metrics.Context {
		t.Fatalf("defaults: turns=%d context=%d err=%v", cfg.MaxTurns, cfg.ContextLimit, err)
	}
	for _, path := range []string{".env", filepath.Join(project, ".env")} {
		if err := os.WriteFile(path, []byte("invalid local config"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GCODER_ENV_FILE", trusted)
	cfg, err = Parse(args, nil)
	if err != nil || cfg.Workspace != project {
		t.Fatalf("trusted global configuration: %v", err)
	}
	t.Setenv("GCODER_ENV_FILE", "nonexistent")
	args = append(args, "--env-file", trusted)
	cfg, err = Parse(args, nil)
	if err != nil || cfg.MaxTurns != 7 || cfg.ContextLimit != 8192 || cfg.Workspace != project {
		t.Fatalf("file settings: turns=%d context=%d workspace=%q err=%v", cfg.MaxTurns, cfg.ContextLimit, cfg.Workspace, err)
	}
	other := t.TempDir()
	t.Setenv("WORKSPACE", other)
	t.Setenv("CONTEXT_LIMIT", "16384")
	cfg, err = Parse(args, nil)
	if err != nil || cfg.Workspace != other || cfg.ContextLimit != 16384 {
		t.Fatalf("environment: workspace=%q context=%d err=%v", cfg.Workspace, cfg.ContextLimit, err)
	}
	for _, cli := range [][]string{
		append([]string{"run", project}, args[1:]...),
		append(slices.Clone(args), project),
		append(args, "--workspace", project),
	} {
		cfg, err := Parse(cli, nil)
		if err != nil || cfg.Workspace != project {
			t.Fatalf("CLI workspace=%q err=%v", cfg.Workspace, err)
		}
	}
}

func TestInvalidRunOptions(t *testing.T) {
	args := mockRun(t)
	for _, extra := range [][]string{
		{"--workspace", ".", "."}, {".", "."}, {""}, {"--workspace="},
		{"--env-file", "missing"}, {"--env-file="},
		{"--context-limit", "0"}, {"--context-limit", "-1"}, {"--context-limit", "1k"},
	} {
		if _, err := Parse(append(args, extra...), nil); err == nil {
			t.Errorf("accepted %q", extra)
		}
	}
}

func TestOfferWorkspace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "new project")
	for _, grant := range []bool{false, true} {
		err := offerWorkspace(path, func(p string) (bool, error) {
			if p != path {
				t.Fatal("wrong workspace")
			}
			return grant, nil
		})
		_, statErr := os.Stat(path)
		if (err == nil) != grant || (statErr == nil) != grant {
			t.Fatalf("grant %t: %v %v", grant, err, statErr)
		}
	}
}

func TestModelContext(t *testing.T) {
	args := mockRun(t)
	for model, want := range map[string]int{
		"gpt-4o": 128000, "gpt-4o-mini": 128000,
		"vendor/gpt-4o": metrics.Context, "gpt-4o-mini-other": metrics.Context,
	} {
		t.Setenv("MODEL_NAME", model)
		cfg, err := Parse(args, nil)
		if err != nil || cfg.ContextLimit != want {
			t.Errorf("%s: context=%d err=%v", model, cfg.ContextLimit, err)
		}
	}
	t.Setenv("CONTEXT_LIMIT", "4096")
	for input, want := range map[string]int{"2048": 2048, strconv.Itoa(metrics.Context + 1): metrics.Context} {
		cfg, err := Parse(append(args, "--context-limit", input), nil)
		if err != nil || cfg.ContextLimit != want {
			t.Errorf("override %s: context=%d err=%v", input, cfg.ContextLimit, err)
		}
	}
}
