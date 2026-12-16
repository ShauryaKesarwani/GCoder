package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gcoder/internal/agent"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestFocusedCompactCommand(t *testing.T) {
	m := newTUI(&agent.Run{Log: &session.Log{}})
	var focus string
	m.ask = func(prompt string) { focus, _ = compactCommand(prompt) }
	m.input.SetValue("/compact keep tests\nand paths")
	m.submit()
	if !m.compacting || focus != "keep tests\nand paths" {
		t.Fatal("focus was treated as a user turn")
	}
	if _, ok := compactCommand("/compactly"); ok {
		t.Fatal("accepted unrelated prompt")
	}
}

func TestTUIConversation(t *testing.T) {
	m := newTUI(&agent.Run{Model: "test-model", Effort: "high", Decisions: "ask", Log: &session.Log{}})
	var submitted string
	m.ask = func(s string) { submitted = s }
	m.input.SetValue("first")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlJ})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("second")})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if submitted != "first\nsecond" || !m.busy {
		t.Fatalf("submitted %q, busy %v", submitted, m.busy)
	}
	cache := 0.875
	m.Update(agent.UsageEvent{Calls: 2, Prompt: 123, Output: 9, CacheRate: &cache})
	m.Update(tuiEvent("  tool \"read\": "))
	m.Update(tuiLive("\033]52;c;bad\aok\n"))
	m.Update(tuiReply{answer: "**Complete**"})
	screen := m.View()
	for _, s := range []string{"test-model", "high", "ask", "87.5%", "123 in", "9 out", "read", "Complete"} {
		if !strings.Contains(ansi.Strip(screen), s) {
			t.Errorf("missing %q in %s", s, screen)
		}
	}
	if m.busy || strings.Contains(screen, "**Complete**") || strings.Contains(screen, "\033]52;") {
		t.Fatalf("bad reply: %q", screen)
	}
	m.Update(tuiLive(strings.Repeat("output\n", 80)))
	m.refresh()
	m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	offset := m.view.YOffset
	m.Update(tuiLive("more\n"))
	m.refresh()
	if m.view.AtBottom() || m.view.YOffset != offset {
		t.Error("live activity moved scrollback")
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 30, Height: 8}} {
		m.Update(size)
		view := m.View()
		if lipgloss.Width(view) > size.Width || lipgloss.Height(view) != size.Height {
			t.Errorf("size %+v: got %dx%d: %q", size, lipgloss.Width(view), lipgloss.Height(view), view)
		}
	}
}

func TestComposerAndScrollKeys(t *testing.T) {
	m := newTUI(&agent.Run{Model: deepseek.Model, Effort: "auto", Log: &session.Log{}})
	m.history.add("", strings.Repeat("scroll\n", 60))
	m.refresh()
	start := m.view.YOffset
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlUp})
	if m.view.YOffset != start-1 {
		t.Fatal("ctrl+up did not scroll")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlDown})
	if m.view.YOffset != start {
		t.Fatal("ctrl+down did not scroll")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.run.Effort != "none" {
		t.Fatal("Tab did not change effort")
	}
	for n := 1; n <= 7; n++ {
		if n > 1 {
			m.Update(tea.KeyMsg{Type: tea.KeyCtrlJ})
		}
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("line")})
		screen := ansi.Strip(m.View())
		if m.input.Height() != min(n, 5) || strings.Count(screen, "›") != 1 || strings.Count(screen, "line") != min(n, 5) || lipgloss.Height(screen) != 24 {
			t.Fatalf("row %d: %s", n, screen)
		}
	}
	m.ask = func(string) {}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.input.Height() != 1 {
		t.Fatal("composer did not collapse")
	}
}

func TestTUIDecisions(t *testing.T) {
	m := newTUI(&agent.Run{})
	for _, tc := range []struct {
		shell bool
		key   tea.KeyMsg
		want  string
	}{
		{true, tea.KeyMsg{Type: tea.KeyEnter}, "Deny"},
		{true, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")}, "Allow once"},
		{false, tea.KeyMsg{Type: tea.KeyEnter}, "second"},
		{false, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")}, "first"},
	} {
		q := tools.Question{Prompt: "Choose", Options: []string{"first", "second"}, Recommended: 2}
		if tc.shell {
			q = tools.Question{Prompt: "Run?", Options: []string{"Deny", "Allow once"}}
		}
		got, err := tuiChoose(t.Context(), func(msg tea.Msg) {
			m.Update(msg)
			m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y"), Paste: true})
			if m.dialog == nil || !strings.Contains(m.View(), q.Prompt) {
				t.Fatal("paste dismissed dialog")
			}
			m.Update(tc.key)
			if m.dialog != nil {
				t.Fatal("dialog still active")
			}
		}, q, tc.shell)
		if err != nil || got != tc.want {
			t.Fatalf("got %q, %v; wanted %q", got, err, tc.want)
		}
	}
}

func TestScrollBehindPrompt(t *testing.T) {
	for _, shell := range []bool{true, false} {
		m := newTUI(&agent.Run{})
		m.history.add("", strings.Repeat("previous line\n", 100))
		m.refresh()
		m.busy = true
		d := &tuiDialog{shell: shell, q: tools.Question{Prompt: "Choose", Options: []string{"No", "Yes"}}}
		m.Update(d)
		start := m.view.YOffset
		m.Update(tea.KeyMsg{Type: tea.KeyCtrlUp})
		if m.view.YOffset != start-1 {
			t.Fatal("chat did not scroll behind dialog")
		}
		m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
		if m.view.YOffset >= start-1 || d.selected != 0 || m.dialog != d {
			t.Fatal("wheel changed decision or failed to scroll")
		}
		m.Update(tea.KeyMsg{Type: tea.KeyDown})
		if d.selected != 1 {
			t.Fatal("arrow selection lost")
		}
	}
}

func TestPromptRecallAndFooter(t *testing.T) {
	m := newTUI(&agent.Run{Log: &session.Log{}})
	m.ask = func(string) {}
	for _, prompt := range []string{"earlier", "last\nprompt"} {
		m.input.SetValue(prompt)
		m.submit()
		m.Update(tuiReply{answer: "answer"})
	}
	m.Update(agent.UsageEvent{ContextEstimate: 94430, ContextLimit: 1000000})
	screen := ansi.Strip(m.View())
	for _, want := range []string{"GCoder Agent", "context 9.4%", "/revert"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("missing %s: %s", want, screen)
		}
	}
	for _, tc := range []struct {
		key  tea.KeyType
		want string
	}{{tea.KeyUp, "last\nprompt"}, {tea.KeyUp, "earlier"}, {tea.KeyDown, "last\nprompt"}, {tea.KeyDown, ""}} {
		m.Update(tea.KeyMsg{Type: tc.key})
		if m.input.Value() != tc.want || m.busy {
			t.Fatalf("recall: %q", m.input.Value())
		}
	}
}

func TestTUILongDialog(t *testing.T) {
	m := newTUI(&agent.Run{})
	m.resize(40, 12)
	q := tools.Question{Prompt: strings.Repeat("long question ", 30), Options: []string{"first", "second"}, Recommended: 2}
	answer, err := tuiChoose(t.Context(), func(msg tea.Msg) {
		m.Update(msg)
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if m.dialog == nil || !strings.Contains(m.View(), "second") {
			t.Fatal("Enter should reveal the hidden selection before accepting")
		}
		m.Update(tea.KeyMsg{Type: tea.KeyUp})
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if m.dialog != nil {
			t.Fatal("visible selection was not submitted")
		}
	}, q, false)
	if answer != "first" || err != nil {
		t.Fatalf("answer %q, error %v", answer, err)
	}
}

type tuiBlockingClient struct{ started chan string }

func (c tuiBlockingClient) Complete(ctx context.Context, request []byte) (deepseek.Response, []byte, error) {
	c.started <- string(request)
	<-ctx.Done()
	return deepseek.Response{}, nil, ctx.Err()
}

type stopOutput struct{ stopped chan struct{} }

func (o stopOutput) Write(b []byte) (int, error) {
	if strings.Contains(string(b), "Turn stopped") {
		select {
		case o.stopped <- struct{}{}:
		default:
		}
	}
	return len(b), nil
}

func TestTUICtrlCContinuesSession(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	log, err := session.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	client := tuiBlockingClient{make(chan string, 1)}
	run := &agent.Run{Effort: "high", Decisions: "ask", MaxTurns: 2, Log: log, Client: client, Tools: tools.Registry{Root: root}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	done := make(chan error, 1)
	out := stopOutput{make(chan struct{}, 2)}
	go func() { done <- richChat(ctx, run, r, out) }()
	go io.WriteString(w, "\x1b[200~first\r\n\r\nsecond\rthird\x1b[201~\r")
	select {
	case request := <-client.started:
		if !strings.Contains(request, `first\n\nsecond\nthird`) {
			t.Fatal("paste was split or submitted early")
		}
		if !strings.Contains(request, `"name":"question"`) {
			t.Error("ask mode did not register the question tool")
		}
	case err := <-done:
		t.Fatalf("unexpected exit: %v", err)
	case <-ctx.Done():
		t.Fatal("turn never started")
	}
	go io.WriteString(w, "\x03")
	select {
	case <-out.stopped:
	case err := <-done:
		t.Fatal("Ctrl+C exited", err)
	case <-ctx.Done():
		t.Fatal("turn did not stop")
	}
	go io.WriteString(w, "continue\r")
	select {
	case request := <-client.started:
		if !strings.Contains(request, `first\n\nsecond\nthird`) || !strings.Contains(request, "continue") {
			t.Fatal("lost history")
		}
	case <-ctx.Done():
		t.Fatal("follow-up never started")
	}
	go io.WriteString(w, "\x03")
	select {
	case <-out.stopped:
	case <-ctx.Done():
		t.Fatal("second stop failed")
	}
	go io.WriteString(w, "/exit\r")
	select {
	case err = <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("Ctrl+C did not stop worker")
	}
	if _, err := os.Stat(filepath.Join(log.Dir, "summary.json")); err != nil {
		t.Fatal(err)
	}
}
