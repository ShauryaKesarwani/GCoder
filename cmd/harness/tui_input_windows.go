package main

import (
	"context"
	"io"
	"os"
	"time"
	"unicode/utf16"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/erikgeiser/coninput"
	"golang.org/x/sys/windows"
)

func consoleInput(input io.Reader) (windows.Handle, uint32, bool) {
	f, ok := input.(*os.File)
	if !ok {
		return 0, 0, false
	}
	h := windows.Handle(f.Fd())
	var mode uint32
	err := windows.GetConsoleMode(h, &mode)
	return h, mode, err == nil
}

func terminalOptions(input io.Reader) []tea.ProgramOption {
	if _, _, ok := consoleInput(input); ok {
		// One reader only. Bubble Tea v1 discards Shift on VK_RETURN and
		// treats console paste records as individual submit keys.
		return []tea.ProgramOption{tea.WithInput(nil), tea.WithoutBracketedPaste()}
	}
	return []tea.ProgramOption{tea.WithMouseCellMotion()}
}

func runTerminal(ctx context.Context, p *tea.Program, input io.Reader, _ io.Writer) error {
	h, mode, ok := consoleInput(input)
	if !ok {
		_, err := p.Run()
		return err
	}
	raw := uint32(windows.ENABLE_EXTENDED_FLAGS | windows.ENABLE_WINDOW_INPUT | windows.ENABLE_MOUSE_INPUT)
	if err := windows.SetConsoleMode(h, raw); err != nil {
		return err
	}
	defer windows.SetConsoleMode(h, mode)
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		err := readConsole(work, h, p.Send)
		done <- err
		if err != nil {
			p.Quit()
		}
	}()
	_, err := p.Run()
	cancel()
	if readErr := <-done; readErr != nil {
		return readErr
	}
	return err
}

// Windows Terminal can intercept Ctrl+V and inject the clipboard as a
// burst of console records. Collect adjacent records before interpreting
// returns so a pasted newline or trailing CR never submits a partial prompt.
func readConsole(ctx context.Context, h windows.Handle, send func(tea.Msg)) error {
	for ctx.Err() == nil {
		state, err := windows.WaitForSingleObject(h, 40)
		if err != nil {
			return err
		}
		if state != windows.WAIT_OBJECT_0 {
			continue
		}
		time.Sleep(12 * time.Millisecond)
		n, err := coninput.GetNumberOfConsoleInputEvents(h)
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		records, err := coninput.ReadNConsoleInputs(h, min(n, 65536))
		if err != nil {
			return err
		}
		var keys []coninput.KeyEventRecord
		for _, record := range records {
			switch e := record.Unwrap().(type) {
			case coninput.KeyEventRecord:
				if e.KeyDown && (e.Char != 0 || specialKeys[e.VirtualKeyCode] != 0) {
					keys = append(keys, e)
				}
			case coninput.WindowBufferSizeEventRecord:
				send(tea.WindowSizeMsg{Width: int(e.Size.X), Height: int(e.Size.Y)})
			case coninput.MouseEventRecord:
				if e.EventFlags == coninput.MOUSE_WHEELED {
					button := tea.MouseButtonWheelUp
					if e.WheelDirection < 0 {
						button = tea.MouseButtonWheelDown
					}
					send(tea.MouseMsg{Button: button, Action: tea.MouseActionPress, X: int(e.MousePositon.X), Y: int(e.MousePositon.Y)})
				}
			}
		}
		sendConsoleKeys(keys, send)
	}
	return nil
}

var specialKeys = map[coninput.VirtualKeyCode]tea.KeyType{
	coninput.VK_RETURN: tea.KeyEnter, coninput.VK_BACK: tea.KeyBackspace, coninput.VK_ESCAPE: tea.KeyEsc,
	coninput.VK_TAB: tea.KeyTab, coninput.VK_LEFT: tea.KeyLeft, coninput.VK_RIGHT: tea.KeyRight,
	coninput.VK_UP: tea.KeyUp, coninput.VK_DOWN: tea.KeyDown, coninput.VK_HOME: tea.KeyHome,
	coninput.VK_END: tea.KeyEnd, coninput.VK_PRIOR: tea.KeyPgUp, coninput.VK_NEXT: tea.KeyPgDown,
	coninput.VK_DELETE: tea.KeyDelete,
}

func sendConsoleKeys(keys []coninput.KeyEventRecord, send func(tea.Msg)) {
	var text []uint16
	pasted := false
	flush := func() {
		if len(text) > 0 {
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: utf16.Decode(text), Paste: pasted || len(text) > 1})
			text = nil
			pasted = false
		}
	}
	for _, e := range keys {
		ctrl := e.ControlKeyState.Contains(coninput.LEFT_CTRL_PRESSED | coninput.RIGHT_CTRL_PRESSED)
		shift := e.ControlKeyState.Contains(coninput.SHIFT_PRESSED)
		kind := specialKeys[e.VirtualKeyCode]
		synthetic := e.VirtualKeyCode == 0 || e.VirtualKeyCode == 0xe7 // VK_PACKET
		if e.Char >= 32 && e.Char != 127 || (synthetic || len(keys) > 1) && (e.Char == '\r' || e.Char == '\n' || e.Char == '\t') {
			pasted = pasted || synthetic
			for range e.RepeatCount {
				text = append(text, uint16(e.Char))
			}
			continue
		}
		flush()
		switch {
		case kind == tea.KeyEnter && shift:
			kind = tea.KeyCtrlJ
		case ctrl && kind == tea.KeyUp:
			kind = tea.KeyCtrlUp
		case ctrl && kind == tea.KeyDown:
			kind = tea.KeyCtrlDown
		case ctrl && kind == tea.KeyLeft:
			kind = tea.KeyCtrlLeft
		case ctrl && kind == tea.KeyRight:
			kind = tea.KeyCtrlRight
		case kind == 0 && ctrl && e.Char > 0 && e.Char < 32:
			kind = tea.KeyType(e.Char)
		}
		if kind != 0 {
			for range e.RepeatCount {
				send(tea.KeyMsg{Type: kind})
			}
		}
	}
	flush()
}
