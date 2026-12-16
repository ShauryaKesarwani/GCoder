package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"gcoder/internal/provider/deepseek"
)

func navigationFixture(t *testing.T) Registry {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	for name, text := range map[string]string{
		"src/a.rs":                "before\r\nA.B\r\na.b\r\nafter\r\n",
		"src/sub/b.rs":            "axb\n",
		"z.txt":                   "a.b\n",
		".env.example":            "example",
		"target/skipped.rs":       "a.b",
		"node_modules/pkg/app.js": "a.b",
	} {
		if err := save(root, name, text); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		".env": "a.b", ".env.local": "a.b", "src/binary": "a.b\x00",
		"large": strings.Repeat("a", maxFile) + "a.b",
	} {
		if err := root.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return Registry{Root: root}
}

func TestNavigation(t *testing.T) {
	r := navigationFixture(t)
	for _, tc := range []struct{ name, args, want string }{
		{"ls", `{}`, ".env.example\nlarge\nnode_modules/\nsrc/\ntarget/\nz.txt"},
		{"stat", `{"path":"src"}`, "directory"},
		{"stat", `{"path":"large"}`, "file: 1048579 bytes"},
		{"ls", `{"path":"src","limit":2}`, "a.rs\nbinary\n[truncated: result limit]"},
		{"find", `{"pattern":"*.rs"}`, "src/a.rs\nsrc/sub/b.rs"},
		{"find", `{"pattern":"src/**/*.rs"}`, "src/a.rs\nsrc/sub/b.rs"},
		{"find", `{"pattern":"sub/?.rs","path":"src"}`, "src/sub/b.rs"},
		{"find", `{"pattern":"*.js"}`, "No matches found"},
		{"grep", `{"pattern":"^a.b$"}`, "src/a.rs:3: a.b\nsrc/sub/b.rs:1: axb\nz.txt:1: a.b"},
		{"grep", `{"pattern":"a.b","literal":true,"ignoreCase":true,"glob":"**/*.rs","context":1}`, "src/a.rs-1- before\nsrc/a.rs:2: A.B\nsrc/a.rs:3: a.b\nsrc/a.rs-4- after"},
		{"grep", `{"pattern":"a.b","limit":1}`, "src/a.rs:3: a.b\n[truncated: result limit]"},
		{"grep", `{"pattern":"^$","path":"src/a.rs"}`, "No matches found"},
		{"grep", `{"pattern":"a.b","path":"target/skipped.rs"}`, "target/skipped.rs:1: a.b"},
	} {
		got, err := r.navigate(t.Context(), deepseek.Function{Name: tc.name, Arguments: tc.args})
		if err != nil || got != tc.want {
			t.Errorf("%s %s: got %q, %v; want %q", tc.name, tc.args, got, err, tc.want)
		}
	}
}

func TestNavigationRejects(t *testing.T) {
	r := navigationFixture(t)
	for _, tc := range []struct{ name, args string }{
		{"ls", `{"path":"../escape"}`}, {"ls", `{"path":"/"}`},
		{"stat", `{"path":".env"}`}, {"stat", `{"path":"../file"}`},
		{"ls", `{"path":"C:\\dir"}`}, {"ls", `{"path":"src/../src"}`},
		{"ls", `{"path":"z.txt"}`}, {"ls", `{"pattern":"*"}`},
		{"ls", `{"limit":0}`}, {"ls", `{"limit":"2"}`},
		{"find", `{"pattern":"["}`}, {"find", `{}`},
		{"find", `{"pattern":"*","path":".git"}`},
		{"grep", `{"pattern":"x","path":".env.local"}`},
		{"grep", `{"pattern":"x","path":"src/binary"}`},
		{"grep", `{"pattern":"x","path":"large"}`},
		{"grep", `{"pattern":"["}`}, {"grep", `{"pattern":"x","glob":"["}`},
		{"grep", `{"pattern":"x","context":-1}`},
	} {
		if _, err := r.navigate(t.Context(), deepseek.Function{Name: tc.name, Arguments: tc.args}); err == nil {
			t.Errorf("accepted %s %s", tc.name, tc.args)
		}
	}
}

func TestNavigationSymlinks(t *testing.T) {
	r := navigationFixture(t)
	if err := r.Root.Symlink(t.TempDir(), "outside"); err != nil {
		t.Skip(err)
	}
	if err := r.Root.Symlink(".env", "alias"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ls", "find", "grep", "stat"} {
		for _, path := range []string{".", "alias", "outside", "outside/nested"} {
			args := map[string]string{"path": path}
			if name == "grep" {
				args["pattern"] = "a.b"
			} else if name == "find" {
				args["pattern"] = "*"
			}
			b, _ := json.Marshal(args)
			got, err := r.navigate(t.Context(), deepseek.Function{Name: name, Arguments: string(b)})
			if (err == nil) != (path == ".") || strings.Contains(got, "alias") || strings.Contains(got, "outside") {
				t.Errorf("%s %s: %q, %v", name, path, got, err)
			}
		}
	}
}

func TestNavigationBoundsAndCancellation(t *testing.T) {
	r := navigationFixture(t)
	if err := save(r.Root, "long", strings.Repeat("界", outputLimit)); err != nil {
		t.Fatal(err)
	}
	call := deepseek.Function{Name: "grep", Arguments: `{"pattern":"界","path":"long"}`}
	got, err := r.navigate(t.Context(), call)
	if err != nil || len(got) > outputLimit || !utf8.ValidString(got) || !strings.HasSuffix(got, "[truncated]") {
		t.Fatalf("result length %d, err %v", len(got), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.navigate(ctx, call); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
