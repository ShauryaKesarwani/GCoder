package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"gcoder/internal/process"
	"gcoder/internal/provider/deepseek"
)

// Every native file operation goes through the same workspace root.
type Registry struct {
	Root            *os.Root
	Shell           process.Shell
	Jobs            *process.Jobs
	Web             *Web
	MCP             *MCP
	Guidance        *Guidance
	Todos           *Todos
	Outputs         *Outputs
	Timeout         time.Duration
	AllowedCommands []string
	StrictShell     bool
	InspectOnly     bool
	Approvals       *ApprovalStats
	Confirm         func(context.Context, string) (bool, error)
	Ask             func(context.Context, Question) (string, error)
	Clean           func(string) string
	Live            func(string)
}

// Run dispatches one model request. Only explicitly listed tools can execute.
func (tools Registry) Run(ctx context.Context, function deepseek.Function) (string, error) {
	if tools.InspectOnly && (function.Name == "write" || function.Name == "edit" || strings.HasPrefix(function.Name, "mcp_")) {
		return "", errors.New("read-only request: answer from existing evidence; do not modify files or invoke mcp tools")
	}
	switch function.Name {
	case "read_output":
		return tools.Outputs.read(function.Arguments)
	case "question":
		return tools.question(ctx, function.Arguments)
	case "read":
		return tools.read(function.Arguments)
	case "write":
		return tools.write(function.Arguments)
	case "edit":
		return tools.edit(function.Arguments)
	case "grep", "find", "ls", "stat":
		return tools.navigate(ctx, function)
	case "todo":
		if tools.Todos == nil {
			return "", errors.New("no todo list in this session")
		}
		return tools.Todos.Run(function.Arguments)
	case "load_skill":
		if tools.Guidance == nil {
			return "", errors.New("no skills in this session")
		}
		if tools.Outputs != nil {
			return tools.Guidance.loadText(function.Arguments)
		}
		return tools.Guidance.Load(function.Arguments)
	case "bash":
		return tools.bash(ctx, function.Arguments)
	case "web_search", "web_fetch":
		if tools.Web == nil {
			return "", errors.New("web tools disabled")
		}
		return tools.Web.run(ctx, function, tools.Clean)
	default:
		if tools.MCP != nil {
			return tools.MCP.Run(ctx, function)
		}
		return "", fmt.Errorf("unknown tool %q", function.Name)
	}
}

// Tool arguments arrive as a JSON string, even though the HTTP response
// itself has already been decoded. Reject unexpected fields before any I/O.
func decodeArguments(arguments string, destination any) error {
	decoder := json.NewDecoder(strings.NewReader(arguments))
	decoder.DisallowUnknownFields()
	if !json.Valid([]byte(arguments)) || decoder.Decode(destination) != nil {
		return errors.New("invalid tool arguments")
	}
	return nil
}

func (tools Registry) read(arguments string) (string, error) {
	var args struct {
		Path          string
		Offset, Limit int
	}
	args.Offset, args.Limit = 1, 200
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Offset < 1 || args.Limit < 1 {
		return "", errors.New("offset and limit must be positive")
	}
	text, err := load(tools.Root, args.Path)
	if err != nil {
		return "", err
	}
	var output strings.Builder
	lineNumber := 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		lineNumber++
		if lineNumber < args.Offset {
			continue
		}
		if lineNumber-args.Offset >= args.Limit || tools.Outputs == nil && output.Len() >= outputLimit {
			fmt.Fprintf(&output, "\n[more at offset %d]", lineNumber)
			break
		}
		output.WriteString(line)
	}
	if args.Offset > lineNumber {
		return "", errors.New("offset past end of file")
	}
	return output.String(), nil
}

func (tools Registry) write(arguments string) (string, error) {
	var args struct {
		Path    string
		Content *string // Missing content must not accidentally empty a file.
	}
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Path == "" || args.Content == nil {
		return "", errors.New("write requires path and content")
	}
	if err := save(tools.Root, args.Path, *args.Content); err != nil {
		return "", err
	}
	return "written", nil
}

func (tools Registry) edit(arguments string) (string, error) {
	var args struct {
		Path, OldText string
		NewText       *string
	}
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Path == "" || args.OldText == "" || args.NewText == nil {
		return "", errors.New(`edit requires path, nonempty oldText and newText in each call; example: {"path":"src/main.rs","oldText":"before","newText":"after"}`)
	}
	text, err := load(tools.Root, args.Path)
	if err != nil {
		return "", err
	}
	// Search from the next byte so overlapping matches also count.
	first := strings.Index(text, args.OldText)
	if first < 0 || strings.Contains(text[first+1:], args.OldText) {
		return "", errors.New("oldText must match exactly once")
	}
	updated := strings.Replace(text, args.OldText, *args.NewText, 1)
	if err := save(tools.Root, args.Path, updated); err != nil {
		return "", err
	}
	return "edited", nil
}

const outputLimit = 16 << 10

// Bound caps tool results before they enter history, without cutting a rune.
func Bound(text string) string {
	const marker = "\n[truncated]"
	if len(text) <= outputLimit {
		return text
	}
	end := outputLimit - len(marker)
	for !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + marker
}
