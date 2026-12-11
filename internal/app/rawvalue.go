package app

import (
	"bufio"
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/ui"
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
	if _, err := fmt.Fprintf(r.out, "\n%s\n\n", ui.Sanitize(r.name)); err != nil {
		return err
	}
	// Escaped, never raw: this writes straight to the terminal, so a control
	// sequence stored in the value would be executed rather than shown.
	safe := ui.Sanitize(r.value)
	if _, err := io.WriteString(r.out, safe); err != nil {
		return err
	}
	tail := "\n\nSelect the value above to copy it, then press Enter to return to kvx.\n"
	if safe != r.value {
		tail = "\n\nThis value contains control characters, shown escaped above, so what\n" +
			"you select is not byte-for-byte the stored value.\nPress Enter to return to kvx.\n"
	}
	if _, err := fmt.Fprint(r.out, tail); err != nil {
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
