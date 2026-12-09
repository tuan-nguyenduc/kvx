package app

import (
	"fmt"
	"io"
	"log/slog"

	tea "charm.land/bubbletea/v2"
)

// Logger records what the app is doing when --debug is on. It logs message
// types and counts only: a secret value must never reach it, so no message
// is ever logged with its contents. See SECURITY.md.
type Logger struct{ l *slog.Logger }

// NewLogger writes redacted debug lines to w. A nil writer disables logging.
func NewLogger(w io.Writer) *Logger {
	if w == nil {
		return nil
	}
	return &Logger{l: slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}))}
}

// msg records that a message reached Update. Only the message type and a
// redacted summary are written, never the payload.
func (d *Logger) msg(m tea.Msg) {
	if d == nil {
		return
	}
	d.l.Debug("msg", "type", fmt.Sprintf("%T", m), "detail", summarize(m))
}

// summarize describes a message without exposing any secret value. Every
// case must stay value-free; the default deliberately says nothing.
func summarize(m tea.Msg) string {
	switch m := m.(type) {
	case subsLoadedMsg:
		return fmt.Sprintf("%d subscriptions", len(m.subs))
	case vaultsLoadedMsg:
		return fmt.Sprintf("%d vaults", len(m.vaults))
	case secretsLoadedMsg:
		return fmt.Sprintf("%d secrets in %s", len(m.secrets), m.vaultURI)
	case secretValueMsg:
		// The name is metadata; the value is not logged, not even its length.
		return "value for " + m.value.Name + " (redacted)"
	case versionsLoadedMsg:
		return fmt.Sprintf("%d versions of %s", len(m.versions), m.name)
	case writeDoneMsg:
		return "write done: " + m.what
	case vaultSearchedMsg:
		if m.err != nil {
			return "search: " + m.vault.Name + " failed"
		}
		return fmt.Sprintf("search: %d secrets in %s", len(m.secrets), m.vault.Name)
	case errMsg:
		if m.diag == nil {
			return "error"
		}
		// Raw is the SDK error from a failed call, which carries no secret
		// value: a value only ever arrives in a successful response.
		raw := ""
		if m.diag.Raw != nil {
			raw = " raw=" + m.diag.Raw.Error()
		}
		return m.diag.Message + raw
	case tea.KeyPressMsg:
		return "key " + m.String()
	case tea.WindowSizeMsg:
		return fmt.Sprintf("%dx%d", m.Width, m.Height)
	default:
		return ""
	}
}
