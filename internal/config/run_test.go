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
	for _, name := range []string{"WORKSPACE", "MAX_TURNS", "CONTEXT_LIMIT", "MODEL_NAME"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("THINKING", "auto")
	t.Setenv("GCODER_ENV_FILE", "")
	t.Setenv("STATE_DIR", t.TempDir())
	return []string{"run", "--base-url", "http://127.0.0.1:8080", "--prompt", "task"}
}

func TestWorkspaceAndTrustedConfig(t *testing.T) {
	args := mockRun(t)
	project := t.TempDir()
	trusted := filepath.Join(t.TempDir(), "trusted.env")
	if err := os.WriteFile(trusted, []byte("WORKSPACE="+project+"\nMAX_TURNS=7\nCONTEXT_LIMIT=8192\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(args, nil)
	if err != nil || cfg.MaxTurns != 60 || cfg.ContextLimit != metrics.Context {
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
