package ui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Dialog is a modal box: either a single-line prompt or a yes/no question.
// A prompt whose value is a secret is masked as it is typed.
type Dialog struct {
	Title   string
	Body    string
	Confirm bool // yes/no instead of a text input

	input textinput.Model
	width int
}

// NewPrompt builds a one-line input dialog. masked hides what is typed,
// for secret values.
func NewPrompt(title, body, placeholder string, masked bool) Dialog {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.Prompt = "> "
	ti.CharLimit = 4096
	if masked {
		ti.EchoMode = textinput.EchoPassword
		ti.EchoCharacter = '•'
	}
	ti.Focus()
	return Dialog{Title: title, Body: body, input: ti}
}

// NewConfirm builds a yes/no dialog.
func NewConfirm(title, body string) Dialog {
	return Dialog{Title: title, Body: body, Confirm: true}
}

// SetWidth sets the dialog width in columns.
func (d *Dialog) SetWidth(w int) {
	d.width = w
	d.input.SetWidth(max(w-8, 8))
}

// Value is what the user typed.
func (d Dialog) Value() string { return d.input.Value() }

// Update feeds a key to the text input. It reports whether the dialog is
// finished and, if so, whether the user accepted it.
func (d Dialog) Update(msg tea.Msg) (Dialog, tea.Cmd, DialogResult) {
	keyMsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		var cmd tea.Cmd
		d.input, cmd = d.input.Update(msg)
		return d, cmd, DialogOpen
	}

	switch keyMsg.String() {
	case "esc", "ctrl+c":
		return d, nil, DialogCancelled
	case "enter":
		if d.Confirm {
			return d, nil, DialogCancelled // a bare enter must not confirm a write
		}
		return d, nil, DialogAccepted
	}

	if d.Confirm {
		switch strings.ToLower(keyMsg.String()) {
		case "y":
			return d, nil, DialogAccepted
		case "n":
			return d, nil, DialogCancelled
		}
		return d, nil, DialogOpen
	}

	var cmd tea.Cmd
	d.input, cmd = d.input.Update(msg)
	return d, cmd, DialogOpen
}

// DialogResult is what a key did to a dialog.
type DialogResult int

// Dialog outcomes.
const (
	DialogOpen DialogResult = iota
	DialogAccepted
	DialogCancelled
)

// View renders the dialog box.
func (d Dialog) View(t Theme) string {
	var b strings.Builder
	b.WriteString(t.Title.Render(d.Title))
	if d.Body != "" {
		b.WriteString("\n" + lipgloss.NewStyle().Width(max(d.width-4, 8)).Render(d.Body))
	}
	b.WriteString("\n\n")
	if d.Confirm {
		b.WriteString(t.Label.Render("y") + " yes   " + t.Label.Render("n") + " no   " +
			t.Label.Render("esc") + " cancel")
	} else {
		b.WriteString(d.input.View())
		b.WriteString("\n\n" + t.Dim.Render("enter continue · esc cancel"))
	}
	return t.PaneFocus.Width(max(d.width, 20)).Render(b.String())
}
