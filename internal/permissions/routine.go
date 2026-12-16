package permissions

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Inspect syntax, never evaluate it. Every branch must qualify independently,
// including the fallback after || and the consumer of a pipeline.
func routine(command, shell string) bool {
	// The Bash parser cannot model PowerShell quoting, aliases or operators.
	if shell == "PowerShell" && !simplePowerShell.MatchString(command) {
		return false
	}
	file, err := syntax.NewParser().Parse(strings.NewReader(command), "")
	if err != nil || len(file.Stmts) == 0 {
		return false
	}
	for _, stmt := range file.Stmts {
		if !routineStatement(stmt) {
			return false
		}
	}
	return true
}

var simplePowerShell = regexp.MustCompile(`^[a-zA-Z0-9_./: -]+$`)

func routineStatement(stmt *syntax.Stmt) bool {
	if stmt.Background || stmt.Coprocess || stmt.Negated {
		return false
	}
	for _, redirect := range stmt.Redirs {
		target := redirect.Word.Lit()
		if redirect.Op == syntax.RdrOut && target == "/dev/null" {
			continue
		}
		if redirect.Op == syntax.DplOut && redirect.N != nil && redirect.N.Value == "2" && target == "1" {
			continue
		}
		return false
	}
	switch cmd := stmt.Cmd.(type) {
	case *syntax.BinaryCmd:
		return routineStatement(cmd.X) && routineStatement(cmd.Y)
	case *syntax.CallExpr:
		if len(cmd.Assigns) != 0 || len(cmd.Args) == 0 {
			return false
		}
		var args []string
		for _, word := range cmd.Args {
			value, ok := literal(word)
			if !ok {
				return false
			}
			args = append(args, value)
		}
		return routineCall(args)
	}
	return false
}

// Accept whole quoted arguments (JSON, formats, paths with spaces), but
// never substitutions, interpolations, concatenated quotes or unquoted globs.
func literal(word *syntax.Word) (string, bool) {
	if len(word.Parts) != 1 {
		return "", false
	}
	switch part := word.Parts[0].(type) {
	case *syntax.Lit:
		return part.Value, !strings.ContainsAny(part.Value, "\\*?[]{}~")
	case *syntax.SglQuoted:
		return part.Value, !part.Dollar
	case *syntax.DblQuoted:
		if len(part.Parts) == 1 && !part.Dollar {
			text, ok := part.Parts[0].(*syntax.Lit)
			if ok && !strings.Contains(strings.ReplaceAll(text.Value, `\n`, ""), `\`) {
				return text.Value, true
			}
		}
	}
	return "", false
}

var programName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.+-]*$`)
var seconds = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?s?$`)

func routineCall(argv []string) bool {
	name, args := argv[0], argv[1:]
	if len(args) == 1 && (args[0] == "--version" || args[0] == "--help" || args[0] == "-V") {
		return slices.Contains(strings.Fields("cargo rustc rustup rustfmt loco git curl curl.exe go python python3 node npm sqlite3 cc"), name)
	}
	switch name {
	case "pwd":
		return len(args) == 0
	case "echo":
		return true
	case "cd":
		return len(args) == 1 && !strings.HasPrefix(args[0], "-") && args[0] != ""
	case "which", "where.exe", "command":
		if name == "command" {
			if len(args) == 0 || args[0] != "-v" {
				return false
			}
			args = args[1:]
		}
		for _, arg := range args {
			if !programName.MatchString(arg) {
				return false
			}
		}
		return len(args) > 0
	case "head", "tail", "ls":
		return true
	case "sleep":
		if len(args) != 1 || !seconds.MatchString(args[0]) {
			return false
		}
		n, err := strconv.ParseFloat(strings.TrimSuffix(args[0], "s"), 64)
		return err == nil && n <= 10
	case "curl", "curl.exe":
		return localCurl(args)
	case "rustc":
		return slices.Equal(args, []string{"-vV"}) || slices.Equal(args, []string{"--version", "--verbose"})
	case "git":
		return slices.Equal(args, []string{"rev-parse", "--show-toplevel"}) || slices.Equal(args, []string{"rev-parse", "--is-inside-work-tree"})
	case "rustup":
		return slices.Equal(args, []string{"show", "active-toolchain"}) || slices.Equal(args, []string{"target", "list", "--installed"})
	case "cargo":
		return slices.Equal(args, []string{"--list"}) || subcommand(args, "new init check build test fmt clippy run tree metadata help") ||
			len(args) >= 2 && args[0] == "loco" && subcommand(args[1:], "start --help --version")
	case "loco":
		return subcommand(args, "new start")
	case "go":
		return subcommand(args, "build test vet fmt run version")
	case "npm":
		return subcommand(args, "test start") || len(args) >= 2 && args[0] == "run" && subcommand(args[1:], "build test dev lint")
	}
	return false
}

// Project commands can execute project code. Keep package installation,
// arbitrary plugins and overrides of tool configuration out of this list.
func subcommand(args []string, allowed string) bool {
	if len(args) == 0 || !slices.Contains(strings.Fields(allowed), args[0]) {
		return false
	}
	for _, arg := range args[1:] {
		if strings.HasPrefix(arg, "--config") || strings.HasPrefix(arg, "-exec") || strings.HasPrefix(arg, "-toolexec") {
			return false
		}
	}
	return true
}
