package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"gcoder/internal/agent"
	"gcoder/internal/search"
	"gcoder/internal/tools"

	"github.com/atotto/clipboard"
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
	opts := []tea.ProgramOption{tea.WithInput(input), tea.WithOutput(output), tea.WithContext(ctx),
		tea.WithAltScreen(), tea.WithoutSignalHandler()}
	p := tea.NewProgram(m, append(opts, terminalOptions(input)...)...)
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
		q := tools.Question{Prompt: fmt.Sprintf("Run %q?", command), Options: shellChoices(command)}
		answer, err := tuiChoose(ctx, p.Send, q, true)
		if err != nil {
			return false, err
		}
		return shellAnswer(conversation, command, answer), nil
	}
	conversation.Tools.Ask = func(ctx context.Context, q tools.Question) (string, error) {
		return tuiChoose(ctx, p.Send, q, false)
	}
	// Start includes the question tool in the frozen schema only in ask mode.
	conversation.EnableRevert = true
	if err := conversation.Start(); err != nil {
		return err
	}
	m.input.CharLimit = conversation.ContextLimit
	m.usage.ContextLimit = conversation.ContextLimit
	work, cancel := context.WithCancel(ctx)
	defer cancel()

	// Register the worker synchronously in Update. Tea commands can start
	// after Run returns, so using a command for Ask could race with Finish.
	var worker sync.WaitGroup
	m.ask = func(prompt string) {
		// Completed turns can own background servers until the session ends.
		turn, stop := context.WithCancel(work)
		m.stop = stop
		worker.Go(func() {
			if focus, ok := compactCommand(prompt); ok {
				status, err := conversation.Compact(turn, focus)
				p.Send(tuiReply{status, err})
				return
			}
			answer, err := conversation.Ask(turn, prompt)
			p.Send(tuiReply{answer, err})
		})
	}
	err := runTerminal(work, p, input, output)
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
	stop          context.CancelFunc
	stopping      bool
	busy          bool
	compacting    bool
	err           error
	started       time.Time
	usage         agent.UsageEvent
	input         textarea.Model
	spin          spinner.Model
	view          viewport.Model
	history       tuiHistory
	prompts       []string
	recall        int
	dialog        *tuiDialog
	width, height int
}

func newTUI(run *agent.Run) *tuiModel {
	input := textarea.New()
	input.ShowLineNumbers = false
	input.Prompt = ""
	input.Placeholder = "Ask GCoder…"
	input.FocusedStyle.Base = input.FocusedStyle.Base.Background(tuiPanel)
	input.FocusedStyle.CursorLine = input.FocusedStyle.CursorLine.Background(tuiPanel)
	input.MaxHeight = 0
	input.Focus()
	m := &tuiModel{run: run, started: time.Now(), input: input, view: viewport.New(0, 0),
		spin: spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(tuiAccent))}
	m.history.add("GCoder", fmt.Sprintf("%d calls per prompt · /help · Ctrl+C stops a turn · /exit quits", run.MaxTurns))
	if run.Tools.Shell.Toolchain != "" {
		m.history.add("GCoder", run.Log.Clean(run.Tools.Shell.Toolchain))
	}
	if run.Tools.Web != nil && run.Tools.Web.Name == "keyless" {
		m.history.add("Web", search.KeylessNotice)
	}
	m.resize(80, 24)
	return m
}

func (m *tuiModel) Init() tea.Cmd { return tea.Batch(textarea.Blink, m.spin.Tick) }

// Bubble Tea v1 formats unrecognized CSI sequences as "?CSI[byte ...]?".
// Handle these events after decoding so stdin keeps its TTY and paste support.
var shiftEnterSequences = map[string]bool{
	fmt.Sprintf("?CSI%v?", []byte("13;2u")):    true, // CSI-u
	fmt.Sprintf("?CSI%v?", []byte("27;2;13~")): true, // xterm modifyOtherKeys
}

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if seq, ok := msg.(fmt.Stringer); ok && shiftEnterSequences[seq.String()] {
		msg = tea.KeyMsg{Type: tea.KeyCtrlJ}
	}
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
		if m.stopping {
			return m, nil
		}
		m.dialog = v
		m.resize(m.width, m.height)
	case tuiReply:
		m.busy = false
		m.dialog = nil
		m.stop = nil
		m.stopping = false
		switch {
		case errors.Is(v.err, context.Canceled):
			m.history.add("GCoder", "Turn stopped. Conversation kept. Send a follow-up to continue.")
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
		case v.Paste:
			if !m.busy && m.dialog == nil {
				v.Runes = []rune(normalizePaste(string(v.Runes)))
				v.Type = tea.KeyRunes
				cmd = m.editInput(v)
			}
		case m.busy && (v.Type == tea.KeyCtrlC || (v.Type == tea.KeyEsc && m.dialog == nil)):
			if m.stop != nil && !m.stopping {
				m.stopping = true
				m.dialog = nil
				m.stop()
			}
		case v.Type == tea.KeyCtrlC:
			m.history.add("GCoder", "No active turn. Use /exit or Ctrl+D on an empty prompt to quit.")
			m.refresh()
		case v.Type == tea.KeyCtrlUp:
			m.view.ScrollUp(1)
		case v.Type == tea.KeyCtrlDown:
			m.view.ScrollDown(1)
		case (v.Type == tea.KeyPgUp || v.Type == tea.KeyPgDown) && !m.dialog.scrollable():
			m.view, cmd = m.view.Update(v)
		case m.dialog != nil:
			m.choose(v)
		case m.busy:
			// Do not queue input or let a pasted prompt approve a command.
		case v.Type == tea.KeyUp && m.recall < len(m.prompts) && (m.input.Value() == "" || m.recalling()):
			m.recall++
			m.setDraft(m.prompts[len(m.prompts)-m.recall])
		case v.Type == tea.KeyDown && m.recalling():
			m.recall--
			if m.recall == 0 {
				m.setDraft("")
			} else {
				m.setDraft(m.prompts[len(m.prompts)-m.recall])
			}
		case v.Type == tea.KeyCtrlV || v.Type == tea.KeyCtrlG:
			text, err := clipboard.ReadAll()
			if err != nil {
				m.history.add("GCoder", "Clipboard unavailable. Try the terminal's Paste command.")
				m.refresh()
			} else {
				cmd = m.editInput(tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(normalizePaste(text))})
			}
		case v.Type == tea.KeyTab:
			m.run.CycleThinking()
		case v.Type == tea.KeyCtrlD && m.input.Value() == "":
			return m, tea.Quit
		case v.Type == tea.KeyCtrlJ || (v.Type == tea.KeyEnter && v.Alt) || v.String() == "shift+enter":
			cmd = m.editInput(tea.KeyMsg{Type: tea.KeyEnter})
		case v.Type == tea.KeyEnter:
			cmd = m.submit()
		default:
			cmd = m.editInput(v)
		}
	case tea.MouseMsg:
		if m.dialog.scrollable() && v.Y >= m.view.Height && v.Y < m.height-2 {
			m.dialog.view, cmd = m.dialog.view.Update(v)
		} else {
			m.view, cmd = m.view.Update(v)
		}
	default:
		if !m.busy {
			cmd = m.editInput(msg)
		}
	}
	return m, cmd
}

func normalizePaste(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func (m *tuiModel) recalling() bool {
	return m.recall > 0 && m.input.Value() == m.prompts[len(m.prompts)-m.recall]
}

func (m *tuiModel) setDraft(text string) {
	m.input.Reset()
	m.editInput(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true})
	m.resize(m.width, m.height)
}

func (m *tuiModel) revert(command string) string {
	n := 1
	fields := strings.Fields(command)
	if len(fields) == 2 {
		n, _ = strconv.Atoi(fields[1])
	}
	if len(fields) > 2 || n < 1 {
		return "Usage: /revert [positive turn count]"
	}
	prompt, estimate, err := m.run.Revert(n)
	if err != nil {
		return err.Error()
	}
	m.usage.ContextEstimate = estimate
	m.history.revert(n)
	m.setDraft(prompt)
	return fmt.Sprintf("Reverted %d chat turn(s). Edit the prompt below. Files and running jobs were not changed.", n)
}

func (m *tuiModel) submit() tea.Cmd {
	prompt := m.input.Value()
	m.recall = 0
	m.input.Reset()
	m.resize(m.width, m.height)
	var text string
	command := strings.TrimSpace(prompt)
	switch command {
	case "":
		return nil
	case "/exit":
		return tea.Quit
	case "/help":
		text = "/todos · /skills · /session · /resume · /compact [focus] (may use one model call) · /exit\n↑/↓ on empty input recalls prompts · /revert [n] restores the prompt and rewinds chat only (default 1, up to 20)\nEnter sends · Shift+Enter or Ctrl+J inserts a line · Ctrl+V or Ctrl+G pastes · Tab changes thinking · Ctrl+↑/↓ scrolls chat even during a choice · Ctrl+C stops a turn · Ctrl+D exits an empty prompt"
	case "/todos":
		text = m.run.Tools.Todos.Display()
	case "/resume":
		text = m.run.Resume()
	case "/skills":
		text = strings.TrimSpace(m.run.Tools.Guidance.Catalog())
		if text == "" {
			text = "No skills found. Add .agents/skills/<name>/SKILL.md and restart."
		}
	case "/session":
		text = fmt.Sprintf("Workspace: %s\nSession: %s", m.run.Tools.Root.Name(), m.run.Log.Dir)
	default:
		if strings.Fields(command)[0] == "/revert" {
			text = m.revert(command)
			break
		}
		_, m.compacting = compactCommand(prompt)
		if !m.compacting {
			if len(m.prompts) == 20 {
				m.prompts = m.prompts[1:]
			}
			m.prompts = append(m.prompts, prompt)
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
