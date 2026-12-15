package tools

import (
	"os"
	"testing"

	"gcoder/internal/provider/deepseek"
)

func TestRoot(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.Symlink(t.TempDir(), "link"); err != nil {
		t.Fatal(err)
	}
	r := Registry{Root: root}
	for _, path := range []string{"../escape", "/etc/passwd", "link/out", ".env", "dir/../file", ".git/config"} {
		if _, err := r.Run(t.Context(), deepseek.Function{Name: "write", Arguments: `{"path":"` + path + `","content":"test"}`}); err == nil {
			t.Fatal(path)
		}
	}
	for _, tc := range []struct {
		name, args, want string
		fail             bool
	}{
		{"write", `{"path":"d/f","content":"aaa\nsecond"}`, "written", false},
		{"edit", `{"path":"d/f","oldText":"aa","newText":"x"}`, "", true},
		{"write", `{"path":"d/f"}`, "", true},
		{"read", `{"path":"d/f","offset":2}`, "second", false},
		{"edit", `{"path":"d/f","oldText":"aaa","newText":"first"}`, "edited", false},
		{"read", `{"path":"d/f"}`, "first\nsecond", false},
	} {
		got, err := r.Run(t.Context(), deepseek.Function{Name: tc.name, Arguments: tc.args})
		if got != tc.want || (err != nil) != tc.fail {
			t.Errorf("%s: %q %v", tc.args, got, err)
		}
	}
}
