package app

import (
	"bufio"
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"
)

// rawValue hands the terminal back to the shell for a moment and writes one
// secret value to it as a single logical line.
//
// The TUI renders into a cell grid, so anything wider than the screen must be
// hard-wrapped with real newlines — and selecting a hard-wrapped value copies
// those newlines with it. Written as one logical line instead, the terminal
// soft-wraps it, and selecting it yields the value unbroken however long it
// is. This is the only way to copy a value longer than the terminal is wide
// when OSC 52 is unavailable.
type rawValue struct {
	name  string
	value string
	in    io.Reader
	out   io.Writer
}

// SetStdin implements tea.ExecCommand.
func (r *rawValue) SetStdin(in io.Reader) { r.in = in }

// SetStdout implements tea.ExecCommand.
func (r *rawValue) SetStdout(out io.Writer) { r.out = out }

// SetStderr implements tea.ExecCommand; the raw dump never uses stderr.
func (r *rawValue) SetStderr(io.Writer) {}

// Run writes the value and waits for the user to finish selecting it.
func (r *rawValue) Run() error {
	if _, err := fmt.Fprintf(r.out, "\n%s\n\n", r.name); err != nil {
		return err
	}
	// No newline inside the value: the terminal soft-wraps it, so a mouse
	// selection copies it as one string.
	if _, err := io.WriteString(r.out, r.value); err != nil {
		return err
	}
	if _, err := fmt.Fprint(r.out, "\n\nSelect the value above to copy it, then press Enter to return to kvx.\n"); err != nil {
		return err
	}
	// Wait for Enter so the value stays on screen long enough to select.
	_, _ = bufio.NewReader(r.in).ReadString('\n')
	return nil
}

// printValue suspends the TUI and dumps the held value to the terminal.
func (m Model) printValue() tea.Cmd {
	value, ok := m.detail.Value()
	if !ok {
		return nil
	}
	return tea.Exec(&rawValue{name: m.detail.Meta().Name, value: value}, func(error) tea.Msg {
		return rawValueDoneMsg{}
	})
}

// rawValueDoneMsg returns control to the TUI after a raw dump.
type rawValueDoneMsg struct{}
