// Package mcp implements a minimal Model Context Protocol client over stdio.
//
// It speaks newline-delimited JSON-RPC 2.0 to a child process: initialize,
// the initialized notification, tools/list and tools/call. Only the pieces
// needed to expose external tools to the agent loop are implemented; no
// resources or prompts. Calls are serialized (one at a time) and each I/O operation
// honors the request context.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ProtocolVersion is the MCP revision this client announces. Servers reply
// with their own revision; we only rely on JSON-RPC framing, so the exact
// value does not restrict features.
const ProtocolVersion = "2025-03-26"

const (
	defaultTimeout = 2 * time.Minute
	maxTools       = 200
	maxText        = 512 << 10 // hard cap before the agent bounds again
	stderrTail     = 8 << 10
)

// Tool is one function an MCP server advertises.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// Config describes how to launch one stdio server.
type Config struct {
	Name    string
	Command string
	Args    []string
	Env     []string // extra NAME=VALUE entries; override allowlisted entries
	Timeout time.Duration
	Stderr  io.Writer // optional diagnostics sink
}

// Server is one MCP child process. Create with New, Start once, then Call;
// Close releases the process when the session ends. Calls must be serialized.
type Server struct {
	cfg     Config
	name    string
	timeout time.Duration

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	output *bufio.Reader
	stderr *diagnosticTail
	tools  []Tool

	mu      chan struct{} // one-slot semaphore: one request in flight
	nextID  int64
	started bool
	closed  bool
}

// New builds a Server without launching anything. Name defaults to the
// sanitized command basename; Timeout defaults to two minutes.
func New(cfg Config) *Server {
	if cfg.Name == "" {
		cfg.Name = sanitize(strings.TrimSuffix(filepath.Base(cfg.Command), filepath.Ext(cfg.Command)))
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	return &Server{cfg: cfg, name: cfg.Name, timeout: cfg.Timeout, mu: make(chan struct{}, 1)}
}

// Name returns the identifier used in tool name prefixes.
func (s *Server) Name() string { return s.name }

// Command returns the configured launch command (for diagnostics).
func (s *Server) Command() string { return s.cfg.Command }

// Start spawns the child, performs the handshake and loads tools/list.
func (s *Server) Start(ctx context.Context) error {
	if s.started || s.closed {
		return errors.New("mcp: server already started or closed")
	}
	if strings.TrimSpace(s.cfg.Command) == "" {
		return errors.New("mcp: empty command for server " + s.name)
	}
	cmd := exec.Command(s.cfg.Command, s.cfg.Args...)
	cmd.Env = serverEnv(s.cfg.Env)
	cmd.WaitDelay = time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("mcp %s: stdin: %w", s.name, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("mcp %s: stdout: %w", s.name, err)
	}
	var stderr diagnosticTail
	cmd.Stderr = &stderr
	if s.cfg.Stderr != nil {
		cmd.Stderr = io.MultiWriter(&stderr, s.cfg.Stderr)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("mcp %s: start %s: %w", s.name, s.cfg.Command, err)
	}
	s.cmd, s.stdin, s.output, s.stderr = cmd, stdin, bufio.NewReader(stdout), &stderr

	if err := s.handshake(ctx); err != nil {
		if !s.closed {
			s.terminate()
			_ = s.cmd.Wait()
			s.closed = true
		}
		return fmt.Errorf("mcp %s: %w", s.name, err)
	}
	s.started = true
	return nil
}

// handshake runs initialize, initialized and tools/list (with pagination).
func (s *Server) handshake(ctx context.Context) error {
	init := struct {
		ProtocolVersion string `json:"protocolVersion"`
		Capabilities    any    `json:"capabilities,omitempty"`
		ClientInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"clientInfo"`
	}{
		ProtocolVersion: ProtocolVersion,
		Capabilities:    map[string]any{},
	}
	init.ClientInfo.Name, init.ClientInfo.Version = "gcoder", "1"
	raw, err := s.call(ctx, "initialize", init)
	if err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	var result struct {
		ProtocolVersion string          `json:"protocolVersion"`
		Capabilities    json.RawMessage `json:"capabilities"`
		ServerInfo      json.RawMessage `json:"serverInfo"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("initialize result: %w", err)
	}
	if result.ProtocolVersion != "" && result.ProtocolVersion != ProtocolVersion {
		return fmt.Errorf("unsupported protocol version %q (client %s)", result.ProtocolVersion, ProtocolVersion)
	}
	if err := s.notify(ctx, "notifications/initialized", nil); err != nil {
		return fmt.Errorf("initialized: %w", err)
	}
	return s.loadTools(ctx)
}

func (s *Server) loadTools(ctx context.Context) error {
	var tools []Tool
	cursor := ""
	for {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := s.call(ctx, "tools/list", params)
		if err != nil {
			return fmt.Errorf("tools/list: %w", err)
		}
		var page struct {
			Tools      []Tool  `json:"tools"`
			NextCursor *string `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return fmt.Errorf("tools/list result: %w", err)
		}
		tools = append(tools, page.Tools...)
		if page.NextCursor == nil || *page.NextCursor == "" || len(tools) > maxTools {
			break
		}
		cursor = *page.NextCursor
	}
	if len(tools) > maxTools {
		return fmt.Errorf("tools/list: more than %d tools", maxTools)
	}
	s.tools = tools
	return nil
}

// List returns the tools loaded by Start, in server order.
func (s *Server) List() []Tool {
	s.mu <- struct{}{}
	defer func() { <-s.mu }()
	if !s.started {
		return nil
	}
	out := make([]Tool, len(s.tools))
	copy(out, s.tools)
	return out
}

// Call runs one tool and returns its text representation. Arguments must be
// a valid JSON object; the server validates them against its input schema.
func (s *Server) Call(ctx context.Context, tool string, arguments json.RawMessage) (string, error) {
	if !json.Valid(arguments) {
		return "", errors.New("mcp: tool arguments are not valid JSON")
	}
	params := struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments,omitempty"`
	}{Name: tool, Arguments: arguments}
	raw, err := s.call(ctx, "tools/call", params)
	if err != nil {
		return "", err
	}
	var result struct {
		Content           []json.RawMessage `json:"content"`
		IsError           bool              `json:"isError"`
		StructuredContent json.RawMessage   `json:"structuredContent"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("mcp %s: tools/call result: %w", s.name, err)
	}
	text, err := renderContent(result.Content)
	if err != nil {
		return "", fmt.Errorf("mcp %s: %w", s.name, err)
	}
	if result.IsError {
		return text, fmt.Errorf("mcp %s: %s", s.name, firstLine(text))
	}
	if len(result.StructuredContent) > 0 && json.Valid(result.StructuredContent) {
		text = joinText(text, "structured: "+string(compactJSON(result.StructuredContent)))
	}
	return bound(text), nil
}

// Close stops the process: EOF on stdin first, then a kill if it lingers.
// On Windows taskkill attempts to stop the whole child tree.
func (s *Server) Close() error {
	s.mu <- struct{}{}
	defer func() { <-s.mu }()
	if !s.started || s.closed {
		return nil
	}
	s.closed = true
	if s.stdin != nil {
		_ = s.stdin.Close()
	}
	done := make(chan struct{})
	go func() {
		_ = s.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		s.terminate()
		<-done
	}
	return nil
}

// terminate signals the child. The caller owns the single call to Wait.
func (s *Server) terminate() {
	if runtime.GOOS == "windows" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "taskkill", "/F", "/T", "/PID", fmt.Sprint(s.cmd.Process.Pid))
		cmd.Env = serverEnv(nil)
		_ = cmd.Run()
	}
	_ = s.cmd.Process.Kill()
}

// call sends one request and waits for its response, skipping server
// notifications (such as logs or tools_changed) that arrive meanwhile.
func (s *Server) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	select {
	case s.mu <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.mu }()
	if s.closed {
		return nil, errors.New("mcp: server terminated after a failed call")
	}
	if s.cmd == nil {
		return nil, errors.New("mcp: server not started")
	}
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	s.nextID++
	id := s.nextID
	req := request{JSONRPC: "2.0", ID: id, Method: method, Params: params}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("mcp %s: encode: %w", s.name, err)
	}
	if err := s.writeMessage(callCtx, payload); err != nil {
		return nil, s.breakdown("write", err)
	}
	for {
		line, err := s.readMessage(callCtx)
		if err != nil {
			return nil, s.breakdown("read", err)
		}
		var msg struct {
			ID     int64           `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *rpcError       `json:"error"`
		}
		if err := json.Unmarshal(line, &msg); err != nil || msg.ID != id {
			continue // notification or stray reply; keep waiting for ours
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("mcp %s: %s (%d)", s.name, msg.Error.Message, msg.Error.Code)
		}
		return msg.Result, nil
	}
}

// readMessage reads one newline-delimited JSON message, honoring the deadline.
func (s *Server) readMessage(ctx context.Context) ([]byte, error) {
	type result struct {
		line []byte
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := s.output.ReadBytes('\n')
		ch <- result{line, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		return bytes.TrimSpace(r.line), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// breakdown handles an I/O failure during a call. The response for the
// failed request may still be in flight, and a concurrent reader would
// corrupt the stream, so the process is torn down and later calls report
// that the server is gone rather than misreading stale bytes.
func (s *Server) breakdown(kind string, err error) error {
	s.terminate()
	_ = s.cmd.Wait()
	s.closed = true
	return s.fail(kind, err)
}

// fail attaches the bounded stderr tail, where MCP servers usually write
// startup errors, to an I/O failure so the agent sees a useful message.
func (s *Server) fail(kind string, err error) error {
	if tail := s.stderr.text(); tail != "" {
		return fmt.Errorf("mcp %s: %s: %w; stderr: %s", s.name, kind, err, tail)
	}
	return fmt.Errorf("mcp %s: %s: %w", s.name, kind, err)
}

// notify sends a one-way message that expects no reply.
func (s *Server) notify(ctx context.Context, method string, params any) error {
	payload, err := json.Marshal(request{JSONRPC: "2.0", Method: method, Params: params})
	if err != nil {
		return err
	}
	writeCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	if err := s.writeMessage(writeCtx, payload); err != nil {
		return s.breakdown("write", err)
	}
	return nil
}

// On cancellation the caller terminates the server and Wait closes the pipe,
// releasing the writer even if the child never reads again.
func (s *Server) writeMessage(ctx context.Context, payload []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.stdin.Write(append(payload, '\n'))
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
