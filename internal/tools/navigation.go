package tools

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gcoder/internal/provider/deepseek"
)

func navigationSchemas() []deepseek.Tool {
	const glob = `Go glob (* ? [abc]) on basenames or slash paths relative to path; ** as a segment matches zero or more directories.`
	const skip = ` Recursive searches skip common build/dependency trees, symlinks and protected paths; .gitignore is not read.`
	return []deepseek.Tool{
		tool("grep", "Search UTF-8 files up to 1 MiB by line with Go regex or literal text. Path defaults to ., or specify one file. Context adds surrounding lines. Optional glob: "+glob+skip, `{
			"type":"object","properties":{
				"pattern":{"type":"string","minLength":1},"path":{"type":"string"},
				"glob":{"type":"string"},"ignoreCase":{"type":"boolean"},"literal":{"type":"boolean"},
				"context":{"type":"integer","minimum":0,"maximum":20},
				"limit":{"type":"integer","minimum":1,"maximum":1000,"default":100}
			},"required":["pattern"],"additionalProperties":false
		}`),
		tool("find", "Find files recursively from path (default .). "+glob+skip, `{
			"type":"object","properties":{
				"pattern":{"type":"string","minLength":1},"path":{"type":"string"},
				"limit":{"type":"integer","minimum":1,"maximum":1000,"default":1000}
			},"required":["pattern"],"additionalProperties":false
		}`),
		tool("ls", "List direct entries of a directory (default .), suffixing directories with /. Omits protected names and symlinks.", `{
			"type":"object","properties":{
				"path":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":1000,"default":500}
			},"additionalProperties":false
		}`),
		tool("stat", "Check a workspace path's type and size without reading its contents.", `{
			"type":"object","properties":{"path":{"type":"string","minLength":1}},
			"required":["path"],"additionalProperties":false
		}`),
	}
}

type navigationArgs struct {
	Path  string
	Limit int
}

func (tools Registry) navigate(ctx context.Context, function deepseek.Function) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(function.Arguments) == "null" {
		return "", errors.New("expected an argument object")
	}
	var args navigationArgs
	var glob string
	var search *lineSearch
	switch function.Name {
	case "stat":
		var target struct{ Path string }
		if err := decodeArguments(function.Arguments, &target); err != nil {
			return "", err
		}
		if err := checkNavigationPath(tools.Root, target.Path); err != nil {
			return "", err
		}
		info, err := tools.Root.Lstat(filepath.FromSlash(target.Path))
		if err != nil {
			return "", err
		}
		if info.IsDir() {
			return "directory", nil
		}
		if !info.Mode().IsRegular() {
			return "", errors.New("expected a regular file or directory")
		}
		return fmt.Sprintf("file: %d bytes", info.Size()), nil
	case "ls":
		args.Limit = 500
		if err := decodeArguments(function.Arguments, &args); err != nil {
			return "", err
		}
	case "find":
		var find struct {
			navigationArgs
			Pattern string
		}
		find.Limit = 1000
		if err := decodeArguments(function.Arguments, &find); err != nil {
			return "", err
		}
		if find.Pattern == "" {
			return "", errors.New("find requires a nonempty glob pattern")
		}
		args, glob = find.navigationArgs, find.Pattern
	case "grep":
		var grep grepArgs
		grep.Limit = 100
		if err := decodeArguments(function.Arguments, &grep); err != nil {
			return "", err
		}
		var err error
		search, err = grep.compile()
		if err != nil {
			return "", err
		}
		args, glob = grep.navigationArgs, grep.Glob
	default:
		return "", errors.New("unknown navigation tool")
	}
	if args.Limit < 1 || args.Limit > 1000 {
		return "", errors.New("limit must be between 1 and 1000")
	}
	match, err := navigationGlob(glob)
	if err != nil {
		return "", err
	}
	if args.Path == "" {
		args.Path = "."
	}
	if err := checkNavigationPath(tools.Root, args.Path); err != nil {
		return "", err
	}

	return tools.walkNavigation(ctx, function.Name, args, match, search)
}

func (tools Registry) walkNavigation(ctx context.Context, operation string, args navigationArgs, match func(string) bool, search *lineSearch) (string, error) {
	out := navigationOutput{remaining: args.Limit, byteLimit: outputLimit}
	if tools.Outputs != nil {
		out.byteLimit = maxFile
	}
	err := fs.WalkDir(tools.Root.FS(), args.Path, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == args.Path {
			if entry.IsDir() {
				return nil
			}
			if search == nil || !entry.Type().IsRegular() {
				return errors.New("expected a directory or, for grep, a regular file")
			}
		}
		if name != args.Path && !navigationNameAllowed(entry.Name()) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if operation == "ls" {
				if err := out.add(entry.Name()+"/", true); err != nil {
					return err
				}
				return fs.SkipDir
			}
			switch strings.ToLower(entry.Name()) {
			case "target", "node_modules", "dist", "build", ".venv", "vendor", "__pycache__", ".cache", ".next":
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if operation == "ls" {
			return out.add(entry.Name(), true)
		}
		relative := strings.TrimPrefix(name, args.Path+"/")
		if name == args.Path {
			relative = entry.Name()
		}
		if !match(relative) {
			return nil
		}
		if search == nil {
			return out.add(name, true)
		}
		if name != args.Path {
			info, err := entry.Info()
			if err != nil || info.Size() > maxFile {
				return nil
			}
		}
		text, err := load(tools.Root, name)
		if err != nil && name != args.Path {
			return nil // Recursive grep skips unreadable, binary and oversized files.
		}
		if err != nil {
			return err
		}
		return search.lines(ctx, name, text, &out)
	})
	if err != nil {
		return "", err
	}
	if out.Len() == 0 {
		if operation == "ls" {
			return "(empty directory)", nil
		}
		return "No matches found", nil
	}
	text := strings.TrimSuffix(out.String(), "\n")
	if tools.Outputs != nil {
		return text, nil
	}
	return Bound(text), nil
}

// Keep directory traversal consistent with the file policy in checkPath.
func navigationNameAllowed(part string) bool {
	return !strings.ContainsAny(part, `:\`) && filepath.IsLocal(part) && !protectedName(part)
}

func checkNavigationPath(root *os.Root, name string) error {
	if name == "." {
		return nil
	}
	if !fs.ValidPath(name) {
		return errors.New("use a workspace-relative path with forward slashes")
	}
	var prefix string
	for part := range strings.SplitSeq(name, "/") {
		if !navigationNameAllowed(part) {
			return fmt.Errorf("invalid or protected workspace path: %q", part)
		}
		prefix = filepath.Join(prefix, part)
		info, err := root.Lstat(prefix)
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return errors.New("symlinks are not supported")
		}
	}
	return nil
}

type navigationOutput struct {
	strings.Builder
	remaining int
	byteLimit int
}

func (out *navigationOutput) add(line string, result bool) error {
	if result {
		if out.remaining == 0 {
			out.WriteString("[truncated: result limit]")
			return fs.SkipAll
		}
		out.remaining--
	}
	out.WriteString(line)
	out.WriteByte('\n')
	if out.Len() > out.byteLimit {
		out.WriteString("[truncated: traversal byte limit]")
		return fs.SkipAll
	}
	return nil
}
