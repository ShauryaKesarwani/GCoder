package tools

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gcoder/internal/provider/deepseek"
)

const (
	skillsDir    = ".agents/skills"
	maxSkillDirs = 256
	maxMetadata  = 4096
	maxCatalog   = 8192
)

// Guidance borrows the workspace root. Only the startup prompt and the
// locations of advertised skills are frozen; bodies are read on demand.
type Guidance struct {
	root    *os.Root
	home    string
	prompt  string
	catalog string
	skills  map[string]skill
}

type skill struct {
	dir, file string // dir: "" for workspace, "." for skills root, otherwise package
	global    bool
}

func (s skill) packaged() bool { return s.dir != "" && s.dir != "." }

func NewGuidance(root *os.Root) (*Guidance, error) {
	g := &Guidance{root: root, skills: make(map[string]skill)}
	file := "AGENTS.md"
	text, err := load(root, file)
	if errors.Is(err, fs.ErrNotExist) {
		file = "agents.md"
		text, err = load(root, file)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("workspace AGENTS.md: %w", err)
	}
	if strings.TrimSpace(text) != "" {
		g.prompt = "Workspace instructions (" + file + ", workspace-wide):\n" + Bound(text)
	}

	// First definition wins: project packages, project standalone, global.
	var catalog strings.Builder
	g.discover(&catalog, false)
	for _, file := range skillFiles {
		g.add(&catalog, root, skill{file: file})
	}
	if home, err := os.UserHomeDir(); err == nil {
		g.home = home
		g.discover(&catalog, true)
	}
	if catalog.Len() > 0 {
		g.catalog = catalog.String()
		g.prompt += "\n\nAvailable skills (use load_skill by name when relevant; skills grant no permissions):\n" + g.catalog
	}
	return g, nil
}

func (g *Guidance) Prompt() string { return g.prompt }

func (g *Guidance) Catalog() string { return g.catalog }

// Reopen the fixed directory on demand so Guidance needs no Close method.
// Never follow a symlink from the skills tree to a sibling in the home.
func (g *Guidance) openSkills(global bool) (*os.Root, error) {
	base := g.root
	if global {
		home, err := os.OpenRoot(g.home)
		if err != nil {
			return nil, err
		}
		defer home.Close()
		base = home
	}
	for _, dir := range []string{".agents", skillsDir} {
		info, err := base.Lstat(dir)
		if err != nil || !info.IsDir() {
			return nil, errors.New("skills directory unavailable")
		}
	}
	return base.OpenRoot(skillsDir)
}

var skillFiles = []string{"SKILL.md", "SKILLS.md", "skill.md", "skills.md"}

func (g *Guidance) discover(catalog *strings.Builder, global bool) {
	root, err := g.openSkills(global)
	if err != nil {
		return
	}
	defer root.Close()
	f, err := root.Open(".")
	if err != nil {
		return
	}
	defer f.Close()
	entries, err := f.ReadDir(maxSkillDirs + 1)
	// Avoid choosing an arbitrary subset in filesystem enumeration order.
	if err != nil || len(entries) > maxSkillDirs {
		return
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			for _, file := range skillFiles {
				g.add(catalog, root, skill{entry.Name(), file, global})
			}
		}
	}
	for _, file := range skillFiles {
		g.add(catalog, root, skill{".", file, global})
	}
}

var skillName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

func (g *Guidance) add(catalog *strings.Builder, root *os.Root, s skill) {
	file := path.Join(s.dir, s.file)
	if checkPath(root, file) != nil {
		return
	}
	f, err := root.Open(file)
	if err != nil {
		return
	}
	defer f.Close()
	name, desc := skillMetadata(io.LimitReader(f, maxMetadata), s)
	if !skillName.MatchString(name) || desc == "" || !utf8.ValidString(desc) || strings.ContainsRune(desc, 0) {
		return
	}
	if _, exists := g.skills[name]; exists {
		return
	}
	source := "project"
	if s.global {
		source = "global"
	}
	line := fmt.Sprintf("- %s (%s): %.256s\n", name, source, strings.Map(stripControls, desc))
	if catalog.Len()+len(line) <= maxCatalog {
		g.skills[name] = s
		catalog.WriteString(line)
	}
}

func stripControls(r rune) rune {
	if r < 32 || (r >= 127 && r < 160) {
		return -1
	}
	return r
}

// Read only the two supported top-level frontmatter fields. Descriptions
// may be simple quoted scalars or indented YAML block text.
func skillMetadata(r io.Reader, s skill) (name, desc string) {
	lines := bufio.NewScanner(r)
	if !lines.Scan() {
		return "", ""
	}
	if strings.TrimPrefix(lines.Text(), "\ufeff") != "---" {
		if strings.EqualFold(s.file, "SKILLS.md") {
			if s.packaged() {
				return s.dir, "Standalone SKILLS.md"
			}
			return "skills", "Standalone SKILLS.md"
		}
		return "", ""
	}
	block := false
	for lines.Scan() {
		line := lines.Text()
		if line == "---" {
			return name, strings.Join(strings.Fields(desc), " ")
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if block {
				desc += " " + strings.TrimSpace(line)
			}
			continue
		}
		block = false
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch key {
		case "name":
			name = strings.Trim(value, `"'`)
		case "description":
			switch value {
			case "|", "|-", "|+", ">", ">-", ">+":
				block = true
			default:
				desc = strings.Trim(value, `"'`)
			}
		}
	}
	return "", ""
}

func skillSchema() deepseek.Tool {
	return tool("load_skill", "Read a catalog skill by name. Optionally pass path to read a relative text reference inside that skill's directory (packaged skills only).", `{
		"type":"object","properties":{"name":{"type":"string","minLength":1},"path":{"type":"string","minLength":1}},
		"required":["name"],"additionalProperties":false
	}`)
}

func (g *Guidance) Load(arguments string) (string, error) {
	text, err := g.loadText(arguments)
	return Bound(text), err
}

func (g *Guidance) loadText(arguments string) (string, error) {
	var args struct {
		Name string
		Path *string
	}
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}
	s, ok := g.skills[args.Name]
	if !ok {
		return "", errors.New("unknown skill; use a name from the startup catalog")
	}
	file := s.file
	if args.Path != nil {
		if !s.packaged() {
			return "", errors.New("standalone skills do not support reference paths")
		}
		file = *args.Path
	}
	root := g.root
	if s.dir != "" {
		tree, err := g.openSkills(s.global)
		if err != nil {
			return "", err
		}
		defer tree.Close()
		root = tree
	}
	if s.packaged() {
		info, err := root.Lstat(s.dir)
		if err != nil || !info.IsDir() {
			return "", errors.New("skill directory unavailable")
		}
		dir, err := root.OpenRoot(s.dir)
		if err != nil {
			return "", err
		}
		defer dir.Close()
		root = dir
	}
	return load(root, file)
}
