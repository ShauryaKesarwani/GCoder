//go:build !windows

package main

import (
	"context"
	"fmt"
	"io"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func terminalOptions(io.Reader) []tea.ProgramOption {
	return []tea.ProgramOption{tea.WithMouseCellMotion()}
}

func runTerminal(_ context.Context, p *tea.Program, _ io.Reader, output io.Writer) error {
	fmt.Fprint(output, ansi.SetModifyOtherKeys1)
	defer fmt.Fprint(output, ansi.ResetModifyOtherKeys)
	_, err := p.Run()
	return err
}
