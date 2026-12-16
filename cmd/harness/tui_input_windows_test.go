package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/erikgeiser/coninput"
)

func TestConsoleReturnAndPaste(t *testing.T) {
	var got []tea.KeyMsg
	send := func(msg tea.Msg) { got = append(got, msg.(tea.KeyMsg)) }
	enter := coninput.KeyEventRecord{VirtualKeyCode: coninput.VK_RETURN, Char: '\r', RepeatCount: 1}
	shift := enter
	shift.ControlKeyState = coninput.SHIFT_PRESSED
	sendConsoleKeys([]coninput.KeyEventRecord{shift}, send)
	sendConsoleKeys([]coninput.KeyEventRecord{enter}, send)
	sendConsoleKeys([]coninput.KeyEventRecord{{Char: 'a', RepeatCount: 1}, enter, enter, {Char: 'b', RepeatCount: 1}, enter}, send)
	if len(got) != 3 || got[0].Type != tea.KeyCtrlJ || got[1].Type != tea.KeyEnter || !got[2].Paste || normalizePaste(string(got[2].Runes)) != "a\n\nb\n" {
		t.Fatal(got)
	}
}
