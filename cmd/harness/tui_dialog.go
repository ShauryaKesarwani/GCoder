package main

import (
	"context"
	"fmt"
	"strings"

	"gcoder/internal/tools"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type tuiDialog struct {
	q            tools.Question
	shell        bool
	selected     int
	answer       chan string
	view         viewport.Model
	selectionRow int
}

func tuiChoose(ctx context.Context, send func(tea.Msg), q tools.Question, shell bool) (string, error) {
	d := &tuiDialog{q: q, shell: shell, selected: max(0, q.Recommended-1),
		answer: make(chan string, 1), view: viewport.New(0, 0)}
	send(d)
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case answer := <-d.answer:
		return answer, nil
	}
}

func (d *tuiDialog) scrollable() bool {
	return d != nil && d.view.TotalLineCount() > d.view.Height
}

func (d *tuiDialog) layout(width, height int) int {
	hint := "Question · ↑/↓ select · Enter or number to answer"
	if d.shell {
		hint = "Shell approval · y allow once · n/Esc deny"
		if len(d.q.Options) == 3 {
			hint += " · a always allow (session)"
		}
	}
	rows := []string{tuiAccent.Render(ansi.Hardwrap(hint, width, true)), ansi.Hardwrap(tuiText(d.q.Prompt), width, true)}
	for i, option := range d.q.Options {
		label := fmt.Sprintf("%d. %s", i+1, tuiText(option))
		if i+1 == d.q.Recommended {
			label += " (recommended)"
		}
		if i == d.selected {
			d.selectionRow = lipgloss.Height(strings.Join(rows, "\n"))
			label = tuiAccent.Render(ansi.Hardwrap("› "+label, width, true))
		} else {
			label = ansi.Hardwrap("  "+label, width, true)
		}
		rows = append(rows, label)
	}
	content := strings.Join(rows, "\n")
	d.view.Width, d.view.Height = width, min(height, lipgloss.Height(content))
	d.view.SetContent(content)
	d.view.SetYOffset(d.view.YOffset)
	return d.view.Height
}

func (m *tuiModel) choose(key tea.KeyMsg) {
	d := m.dialog
	if key.Paste || m.width < 12 || m.height < 7 {
		return
	}
	n := len(d.q.Options)
	switch key.String() {
	case "pgup", "pgdown":
		d.view, _ = d.view.Update(key)
		return
	case "up", "down", "tab":
		step := 1
		if key.Type == tea.KeyUp {
			step = -1
		}
		d.selected = (d.selected + step + n) % n
		d.layout(d.view.Width, d.view.Height)
		d.view.SetYOffset(d.selectionRow - d.view.Height/2)
		return
	case "a", "A":
		if !d.shell || n != 3 {
			return
		}
		d.selected = 2
	case "y", "Y", "n", "N", "esc":
		if !d.shell {
			return
		}
		d.selected = 0
		if strings.EqualFold(key.String(), "y") {
			d.selected = 1
		}
	case "enter":
		if d.selectionRow < d.view.YOffset || d.selectionRow >= d.view.YOffset+d.view.Height {
			d.view.SetYOffset(d.selectionRow - d.view.Height/2)
			return
		}
	default:
		if len(key.Runes) != 1 || key.Runes[0] < '1' || key.Runes[0] > '0'+rune(n) {
			return
		}
		d.selected = int(key.Runes[0] - '1')
	}
	answer := d.q.Options[d.selected]
	m.history.add("Decision", d.q.Prompt+"\n› "+answer)
	m.dialog = nil
	m.resize(m.width, m.height)
	d.answer <- answer
}
