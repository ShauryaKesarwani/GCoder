package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func guidanceRoots(t *testing.T) (*os.Root, *os.Root) {
	t.Helper()
	open := func() *os.Root {
		r, err := os.OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close() })
		return r
	}
	project, home := open(), open()
	t.Setenv("HOME", home.Name())
	t.Setenv("USERPROFILE", home.Name())
	return project, home
}

func putGuidance(t *testing.T, r *os.Root, file, text string) {
	t.Helper()
	if err := save(r, file, text); err != nil {
		t.Fatal(err)
	}
}

func TestGuidanceSnapshot(t *testing.T) {
	root, home := guidanceRoots(t)
	g, err := NewGuidance(root)
	if err != nil || g.Prompt() != "" {
		t.Fatalf("empty workspace: %v %v", g, err)
	}
	const file = ".agents/skills/code/SKILL.md"
	const header = "---\r\nname: 'review'\r\ndescription: >-\r\n  Check changes:\r\n  run tests\r\n---\r\n"
	putGuidance(t, root, "AGENTS.md", "Use Go")
	putGuidance(t, root, "nested/AGENTS.md", "nested")
	putGuidance(t, root, file, header+"private body")
	putGuidance(t, root, ".agents/skills/broken/SKILL.md", "---\nname: broken\ndescription: incomplete")
	putGuidance(t, home, file, "---\nname: review\ndescription: shadowed\n---\nignored")
	putGuidance(t, home, ".agents/skills/global/SKILL.md", "---\nname: format\ndescription: \"Format files\"\n---\nglobal body")
	putGuidance(t, root, "SKILLS.md", "standalone body")
	g, err = NewGuidance(root)
	if err != nil {
		t.Fatal(err)
	}
	prompt := g.Prompt()
	for _, want := range []string{"AGENTS.md", "Use Go", "review (project): Check changes: run tests", "format (global): Format files", "skills (project)"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("missing %q in %q", want, prompt)
		}
	}
	for _, unwanted := range []string{"body", "nested", "incomplete", "shadowed"} {
		if strings.Contains(prompt, unwanted) {
			t.Errorf("unexpected %q in %q", unwanted, prompt)
		}
	}
	putGuidance(t, root, "AGENTS.md", "Changed")
	putGuidance(t, root, file, header+"updated body")
	for name, suffix := range map[string]string{"review": "updated body", "format": "global body", "skills": "standalone body"} {
		text, err := g.Load(`{"name":"` + name + `"}`)
		if err != nil || !strings.HasSuffix(text, suffix) {
			t.Errorf("%s: %q %v", name, text, err)
		}
	}
	if g.Prompt() != prompt {
		t.Error("startup prefix changed")
	}
}

func TestGuidanceScope(t *testing.T) {
	root, home := guidanceRoots(t)
	const dir = ".agents/skills/sample"
	putGuidance(t, home, dir+"/SKILL.md", "---\nname: sample\ndescription: Test\n---\nbody")
	putGuidance(t, home, dir+"/refs/doc.md", "reference")
	putGuidance(t, home, ".agents/skills/secret", "secret")
	putGuidance(t, root, ".agents/skills/SKILLS.md", "standalone")
	if err := home.Symlink("../secret", dir+"/link"); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	g, err := NewGuidance(root)
	if err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		`{"name":"sample","path":"refs/doc.md"}`: "reference",
		`{"name":"skills"}`:                      "standalone",
	} {
		if got, err := g.Load(args); err != nil || got != want {
			t.Errorf("%s: %q %v", args, got, err)
		}
	}
	for _, args := range []string{
		`{}`, `{"name":"../secret"}`, `{"name":"sample","extra":1}`,
		`{"name":"sample","path":"../secret"}`, `{"name":"sample","path":"/etc/passwd"}`,
		`{"name":"sample","path":"link"}`, `{"name":"skills","path":"sample/SKILL.md"}`,
	} {
		if got, err := g.Load(args); err == nil || got != "" {
			t.Errorf("accepted %s: %q %v", args, got, err)
		}
	}
	if err := home.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := home.Symlink("sample-moved", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Load(`{"name":"sample"}`); err == nil {
		t.Error("followed replaced skill directory")
	}
	if err := root.Symlink(filepath.Join(home.Name(), "secret"), "AGENTS.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewGuidance(root); err == nil {
		t.Error("accepted symlinked instructions")
	}
}

func TestGuidanceBounds(t *testing.T) {
	root, _ := guidanceRoots(t)
	long := strings.Repeat("界", outputLimit)
	putGuidance(t, root, "AGENTS.md", long)
	putGuidance(t, root, "SKILLS.md", long)
	g, err := NewGuidance(root)
	if err != nil {
		t.Fatal(err)
	}
	text, err := g.Load(`{"name":"skills"}`)
	if err != nil || len(text) > outputLimit {
		t.Fatalf("skill: length %d, %v", len(text), err)
	}
	for _, result := range []string{g.Prompt(), text} {
		if !utf8.ValidString(result) || !strings.Contains(result, "[truncated]") || len(result) > outputLimit+maxCatalog+256 {
			t.Errorf("invalid truncation: %d bytes", len(result))
		}
	}
}
