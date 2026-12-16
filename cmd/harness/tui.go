package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"gcoder/internal/agent"
	"gcoder/internal/tools"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

type tuiProgress func(tea.Msg)
type tuiEvent string
type tuiLive string
type tuiReply struct {
	answer string
	err    error
}

func (send tuiProgress) Write(p []byte) (int, error) {
	send(tuiEvent(p))
	return len(p), nil
}

func richChat(ctx context.Context, conversation *agent.Run, input io.Reader, output io.Writer) error {
	m := newTUI(conversation)
	p := tea.NewProgram(m, tea.WithInput(input), tea.WithOutput(output), tea.WithContext(ctx),
		tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithoutSignalHandler())
	progress, usage := conversation.Progress, conversation.OnUsage
	live, confirm, ask := conversation.Tools.Live, conversation.Tools.Confirm, conversation.Tools.Ask
	defer func() {
		conversation.Progress, conversation.OnUsage = progress, usage
		conversation.Tools.Live, conversation.Tools.Confirm, conversation.Tools.Ask = live, confirm, ask
	}()
	conversation.Progress = tuiProgress(p.Send)
	conversation.Tools.Live = func(text string) { p.Send(tuiLive(text)) }
	conversation.OnUsage = func(u agent.UsageEvent) { p.Send(u) }
	conversation.Tools.Confirm = func(ctx context.Context, command string) (bool, error) {
		q := tools.Question{Prompt: fmt.Sprintf("Run %q?", command), Options: []string{"Deny", "Allow once"}}
		answer, err := tuiChoose(ctx, p.Send, q, true)
		return answer == q.Options[1], err
	}
	conversation.Tools.Ask = func(ctx context.Context, q tools.Question) (string, error) {
		return tuiChoose(ctx, p.Send, q, false)
	}
	// Start includes the question tool in the frozen schema only in ask mode.
	if err := conversation.Start(); err != nil {
		return err
	}
	m.input.CharLimit = conversation.ContextLimit
	work, cancel := context.WithCancel(ctx)

	// Register the worker synchronously in Update. Tea commands can start
	// after Run returns, so using a command for Ask could race with Finish.
	var worker sync.WaitGroup
	m.ask = func(prompt string) {
		worker.Go(func() {
			if strings.TrimSpace(prompt) == "/compact" {
				status, err := conversation.Compact(work)
				p.Send(tuiReply{status, err})
				return
			}
			answer, err := conversation.Ask(work, prompt)
			p.Send(tuiReply{answer, err})
		})
	}
	_, err := p.Run()
	cancel()
	worker.Wait()
	conversation.Progress = progress
	if progress == nil {
		conversation.Progress = output
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return conversation.Finish(errors.Join(err, m.err))
}

type tuiModel struct {
	run           *agent.Run
	ask           func(string)
	busy          bool
	compacting    bool
	err           error
	started       time.Time
	usage         agent.UsageEvent
	input         textarea.Model
	spin          spinner.Model
	view          viewport.Model
	history       tuiHistory
	dialog        *tuiDialog
	width, height int
}

func newTUI(run *agent.Run) *tuiModel {
	input := textarea.New()
	input.ShowLineNumbers = false
	input.Prompt = "› "
	input.Placeholder = "Ask GCoder…"
	input.FocusedStyle.Prompt = tuiAccent
	input.FocusedStyle.Base = input.FocusedStyle.Base.Background(tuiPanel)
	input.FocusedStyle.CursorLine = input.FocusedStyle.CursorLine.Background(tuiPanel)
	input.MaxHeight = 0
	input.Focus()
	m := &tuiModel{run: run, started: time.Now(), input: input, view: viewport.New(0, 0),
		spin: spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(tuiAccent))}
	m.history.add("GCoder", fmt.Sprintf("%d calls per prompt · /help for commands · Ctrl+C exits", run.MaxTurns))
	m.resize(80, 24)
	return m
}

func (m *tuiModel) Init() tea.Cmd { return tea.Batch(textarea.Blink, m.spin.Tick) }

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(v.Width, v.Height)
	case spinner.TickMsg:
		m.spin, cmd = m.spin.Update(v)
		m.refresh()
	case tuiEvent:
		if text, ok := strings.CutPrefix(string(v), "  Agent · "); ok {
			m.history.add("Agent", text)
		} else {
			m.history.add("", string(v))
		}
	case tuiLive:
		m.history.add("", string(v))
	case agent.UsageEvent:
		m.usage = v
	case *tuiDialog:
		m.dialog = v
		m.resize(m.width, m.height)
	case tuiReply:
		m.busy = false
		m.dialog = nil
		switch {
		case errors.Is(v.err, agent.ErrTurnLimit):
			m.history.add("GCoder", "Call limit reached. Background jobs stopped. Send a follow-up to continue.")
		case errors.Is(v.err, io.EOF):
			return m, tea.Quit
		case v.err != nil:
			m.err = v.err
			return m, tea.Quit
		case m.compacting:
			m.history.add("GCoder", v.answer)
		default:
			m.history.add("Agent", v.answer)
		}
		m.compacting = false
		m.resize(m.width, m.height)
		cmd = m.input.Focus()
	case tea.KeyMsg:
		switch {
		case v.Type == tea.KeyCtrlC:
			if m.busy {
				m.err = context.Canceled
			}
			return m, tea.Quit
		case m.dialog != nil:
			m.choose(v)
		case v.Type == tea.KeyPgUp || v.Type == tea.KeyPgDown:
			m.view, cmd = m.view.Update(v)
		case m.busy:
			// Do not queue input or let a pasted prompt approve a command.
		case v.Type == tea.KeyCtrlD && m.input.Value() == "":
			return m, tea.Quit
		case v.Type == tea.KeyCtrlJ || (v.Type == tea.KeyEnter && v.Alt) || v.String() == "shift+enter":
			m.input, cmd = m.input.Update(tea.KeyMsg{Type: tea.KeyEnter})
		case v.Type == tea.KeyEnter:
			cmd = m.submit()
		default:
			m.input, cmd = m.input.Update(v)
		}
	case tea.MouseMsg:
		if m.dialog != nil {
			m.dialog.view, cmd = m.dialog.view.Update(v)
		} else {
			m.view, cmd = m.view.Update(v)
		}
	default:
		if !m.busy {
			m.input, cmd = m.input.Update(msg)
		}
	}
	return m, cmd
}

func (m *tuiModel) submit() tea.Cmd {
	prompt := m.input.Value()
	m.input.Reset()
	var text string
	switch strings.TrimSpace(prompt) {
	case "":
		return nil
	case "/exit":
		return tea.Quit
	case "/help":
		text = "/todos · /skills · /session · /exit\nEnter sends · Ctrl+J or Alt+Enter inserts a line · PgUp/PgDn or mouse wheel scrolls · Ctrl+C exits"
	case "/todos":
		text = m.run.Tools.Todos.Display()
	case "/skills":
		text = strings.TrimSpace(m.run.Tools.Guidance.Catalog())
		if text == "" {
			text = "No skills found. Add .agents/skills/<name>/SKILL.md and restart."
		}
	case "/session":
		text = fmt.Sprintf("Workspace: %s\nSession: %s", m.run.Tools.Root.Name(), m.run.Log.Dir)
	default:
		m.compacting = strings.TrimSpace(prompt) == "/compact"
		if !m.compacting {
			m.history.add("You", m.run.Log.Clean(prompt))
		}
		m.input.Blur()
		m.busy = true
		m.ask(prompt)
	}
	if text != "" {
		m.history.add("GCoder", m.run.Log.Clean(text))
	}
	m.refresh()
	m.view.GotoBottom()
	return nil
}
