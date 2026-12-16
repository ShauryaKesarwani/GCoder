package main

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	tuiAccent = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81"))
	tuiAgent  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	tuiMuted  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	tuiPanel  = lipgloss.AdaptiveColor{Light: "189", Dark: "235"}
	tuiFrame  = lipgloss.NewStyle().Background(tuiPanel).Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("69")).Padding(0, 1)
)

// Keep terminal control sequences out of untrusted model and shell text.
func tuiText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

type tuiBlock struct {
	role, text, rendered string
}

type tuiHistory struct {
	blocks []tuiBlock
	bytes  int
	width  int
	dirty  bool
	md     *glamour.TermRenderer
}

func (h *tuiHistory) add(role, text string) {
	const limit = 256 << 10
	if len(text) > limit {
		text = "…\n" + text[len(text)-limit+4:]
	}
	text = tuiText(text)
	if text == "" {
		return
	}
	h.dirty = true
	h.bytes += len(text)
	// Progress writes can be fragments of the same tool line.
	if n := len(h.blocks); role == "" && n > 0 && h.blocks[n-1].role == "" && len(h.blocks[n-1].text)+len(text) <= 4096 {
		last := &h.blocks[n-1]
		last.text += text
		last.rendered = ""
	} else {
		h.blocks = append(h.blocks, tuiBlock{role: role, text: text})
	}
	for h.bytes > limit || len(h.blocks) > 512 {
		h.bytes -= len(h.blocks[0].text)
		h.blocks[0] = tuiBlock{}
		h.blocks = h.blocks[1:]
	}
}

func (h *tuiHistory) revert(n int) {
	for len(h.blocks) > 0 && n > 0 {
		i := len(h.blocks) - 1
		if h.blocks[i].role == "You" {
			n--
		}
		h.bytes -= len(h.blocks[i].text)
		h.blocks[i] = tuiBlock{}
		h.blocks = h.blocks[:i]
	}
	h.dirty = true
}

// Only format new blocks on a spinner tick, except when the width changes.
func (m *tuiModel) refresh() {
	h := &m.history
	width := m.view.Width
	if !h.dirty && h.width == width {
		return
	}
	if h.width != width {
		h.width = width
		h.md, _ = glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(max(20, width-1)))
		for i := range h.blocks {
			h.blocks[i].rendered = ""
		}
	}
	var transcript strings.Builder
	for i := range h.blocks {
		b := &h.blocks[i]
		if b.rendered == "" {
			body := strings.TrimRight(b.text, "\n")
			if b.role == "Agent" && h.md != nil && width >= 22 {
				if markdown, err := h.md.Render(body); err == nil {
					body = strings.Trim(markdown, "\n")
				}
			}
			body = ansi.Hardwrap(body, width, true)
			if b.role == "" {
				b.rendered = tuiMuted.Render(body)
			} else {
				label, style := b.role, tuiAccent
				if label == "Agent" {
					label = "GCoder Agent"
				}
				if label == "GCoder Agent" || label == "GCoder" {
					style = tuiAgent
				}
				b.rendered = style.Render(label) + "\n" + body + "\n"
			}
		}
		transcript.WriteString(b.rendered)
		transcript.WriteByte('\n')
	}
	follow := m.view.AtBottom()
	m.view.SetContent(strings.TrimRight(transcript.String(), "\n"))
	if follow {
		m.view.GotoBottom()
	}
	h.dirty = false
}

func (m *tuiModel) inputRows() int {
	maxRows := min(5, max(1, m.height-5))
	if m.input.LineCount() >= maxRows {
		return maxRows
	}
	soft := lipgloss.Height(ansi.Wrap(m.input.Value()+" ", m.input.Width(), ""))
	return min(maxRows, max(soft, m.input.LineCount()+m.input.LineInfo().Height-1))
}

func (m *tuiModel) editInput(msg tea.Msg) tea.Cmd {
	// Grow before the textarea scrolls its internal viewport past line one.
	previous := m.input.Height()
	m.input.SetHeight(min(5, max(1, m.height-5)))
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	rows := m.inputRows()
	m.input.SetHeight(rows)
	if previous != rows {
		m.resize(m.width, m.height)
	}
	return cmd
}

func (m *tuiModel) resize(width, height int) {
	follow := m.view.AtBottom()
	m.width, m.height = max(1, width), max(1, height)
	m.input.SetWidth(max(4, width-6))
	m.input.SetHeight(m.inputRows())
	panel := m.input.Height()
	if m.dialog != nil {
		panel = m.dialog.layout(max(4, width-4), max(1, height-6))
	}
	m.view.Width = m.width
	m.view.Height = max(1, height-panel-4) // panel borders + two footer rows
	m.refresh()
	if follow || m.view.PastBottom() {
		m.view.GotoBottom()
	}
}

func (m *tuiModel) footer() string {
	u := m.usage
	cache := "—"
	if u.CacheRate != nil {
		cache = fmt.Sprintf("%.1f%%", *u.CacheRate*100)
	}
	status := "Ready"
	if m.dialog != nil {
		status = "Choose"
	} else if m.busy {
		status = m.spin.View() + " Working"
	}
	line := fmt.Sprintf("%s · %s · %s · %s · %s", tuiText(m.run.Model), m.run.Effort, m.run.Decisions,
		time.Since(m.started).Truncate(time.Second), status)
	if m.dialog != nil {
		line = "Ctrl+↑/↓ scroll chat · " + line
	} else if !m.busy {
		hint := "↑ history · /revert [n] edit last turn"
		if strings.HasPrefix(m.input.Value(), "/rev") {
			line = "/revert [n] · rewind chat only (default 1) and edit the prompt"
		} else if lipgloss.Width(line)+lipgloss.Width(hint)+3 <= m.width {
			line += " · " + hint
		} else {
			line += " · /revert"
		}
	}
	stats := fmt.Sprintf("cache %s · %d in · %d out · %d calls", cache, u.Prompt, u.Output, u.Calls)
	if u.ContextLimit > 0 {
		stats = fmt.Sprintf("context %.1f%% · %s", 100*float64(u.ContextEstimate)/float64(u.ContextLimit), stats)
		stats += fmt.Sprintf(" · ~%d/%d", u.ContextEstimate, u.ContextLimit)
	}
	if m.dialog != nil && m.dialog.view.TotalLineCount() > m.dialog.view.Height {
		stats = fmt.Sprintf("PgUp/PgDn · %.0f%% · %s", m.dialog.view.ScrollPercent()*100, stats)
	}
	return ansi.Truncate(line, m.width, "…") + "\n" + tuiMuted.Render(ansi.Truncate(stats, m.width, "…"))
}

func (m *tuiModel) View() string {
	if m.width < 12 || m.height < 7 {
		return ansi.Truncate("Resize terminal · /exit quits", m.width, "…")
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, tuiAccent.Background(tuiPanel).Render("› "), m.input.View())
	frame := tuiFrame.Width(m.width - 2)
	if m.dialog != nil {
		body = m.dialog.view.View()
		frame = frame.BorderForeground(lipgloss.Color("214"))
	} else if m.busy {
		status := "Working · Ctrl+C stops this turn"
		if m.stopping {
			status = "Stopping…"
		}
		body = tuiMuted.Height(m.input.Height()).Render(ansi.Truncate(status, m.width-4, "…"))
	}
	return m.view.View() + "\n" + frame.Render(body) + "\n" + m.footer()
}
