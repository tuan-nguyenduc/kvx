package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// Detail renders one secret. The value is held here and nowhere else, and
// Clear wipes it; see SECURITY.md.
type Detail struct {
	meta     azure.SecretMeta
	value    string
	hasValue bool
	revealed bool
	loading  bool
	width    int
	height   int
}

// SetMeta shows a secret's metadata and drops any value already held.
func (d *Detail) SetMeta(m azure.SecretMeta) {
	d.Clear()
	d.meta = m
}

// SetValue stores a fetched value, still masked.
func (d *Detail) SetValue(v azure.SecretValue) {
	d.meta = v.SecretMeta
	d.value = v.Value
	d.hasValue = true
	d.revealed = false
	d.loading = false
}

// Clear wipes the secret value from memory and re-masks.
func (d *Detail) Clear() {
	d.value = ""
	d.hasValue = false
	d.revealed = false
	d.loading = false
}

// SetLoading marks the value as being fetched.
func (d *Detail) SetLoading(b bool) { d.loading = b }

// SetSize sets the pane's inner size.
func (d *Detail) SetSize(w, h int) { d.width, d.height = w, h }

// Meta returns the displayed secret's metadata.
func (d *Detail) Meta() azure.SecretMeta { return d.meta }

// Empty reports whether there is nothing to show.
func (d *Detail) Empty() bool { return d.meta.Name == "" }

// HasValue reports whether a value has been fetched.
func (d *Detail) HasValue() bool { return d.hasValue }

// Revealed reports whether the value is currently shown in clear text.
func (d *Detail) Revealed() bool { return d.revealed }

// Mask hides the value again, keeping it loaded.
func (d *Detail) Mask() { d.revealed = false }

// ToggleReveal shows or hides the value. It reports the new state.
func (d *Detail) ToggleReveal() bool {
	if !d.hasValue {
		return false
	}
	d.revealed = !d.revealed
	return d.revealed
}

// Value returns the secret value for copying. Callers must not log it.
func (d *Detail) Value() (string, bool) { return d.value, d.hasValue }

// View renders the detail pane.
func (d Detail) View(t Theme, spinner string) string {
	if d.Empty() {
		return t.Dim.Render("No secret selected.")
	}

	rows := [][2]string{{"name", d.meta.Name}}

	switch {
	case d.loading:
		rows = append(rows, [2]string{"value", spinner + " loading"})
	case !d.hasValue:
		rows = append(rows, [2]string{"value", t.Dim.Render("press v to load and reveal")})
	case d.revealed:
		// Rendered full width below, not in the label column: an indented
		// wrap would put spaces inside a value someone selects by hand.
		rows = append(rows, [2]string{"value", t.Dim.Render("shown below")})
	default:
		rows = append(rows, [2]string{"value", Mask(d.value)})
	}

	if d.meta.Version != "" {
		rows = append(rows, [2]string{"version", shortVersion(d.meta.Version)})
	}
	if d.meta.Updated != nil {
		rows = append(rows, [2]string{"updated", d.meta.Updated.Format("2006-01-02") + t.Dim.Render(" ("+ago(*d.meta.Updated)+")")})
	}
	if d.meta.Expires != nil {
		rows = append(rows, [2]string{"expires", ExpiryText(t, *d.meta.Expires)})
	}
	if d.meta.ContentType != "" {
		rows = append(rows, [2]string{"type", d.meta.ContentType})
	}
	if !d.meta.Enabled {
		rows = append(rows, [2]string{"status", t.Error.Render("disabled")})
	}
	for _, k := range sortedKeys(d.meta.Tags) {
		rows = append(rows, [2]string{"tag " + k, d.meta.Tags[k]})
	}

	var b strings.Builder
	for _, r := range rows {
		label := t.Label.Render(fmt.Sprintf("%-8s", r[0]))
		value := r[1]
		if w := d.width - 9; w > 0 {
			value = lipgloss.NewStyle().Width(w).Render(value)
		}
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, label+" ", value))
		b.WriteByte('\n')
	}

	// The revealed value gets the full pane width with no indent, so a
	// mouse drag selects exactly the value — the fallback when a terminal
	// ignores OSC 52 (browser-based Azure Bastion, for one).
	if d.revealed {
		b.WriteByte('\n')
		b.WriteString(t.Label.Render("value") + t.Dim.Render(" — select to copy if c does nothing"))
		b.WriteByte('\n')
		value := d.value
		if d.width > 0 {
			value = lipgloss.NewStyle().Width(d.width).Render(value)
		}
		b.WriteString(value)
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func shortVersion(v string) string {
	if len(v) <= 8 {
		return v
	}
	return v[:8] + "…"
}

// ExpiryText renders an expiry date with a warning or error colour.
func ExpiryText(t Theme, exp time.Time) string {
	d := time.Until(exp)
	date := exp.Format("2006-01-02")
	switch {
	case d < 0:
		return t.Error.Render(date + " (expired)")
	case d < 30*24*time.Hour:
		return t.Warn.Render(fmt.Sprintf("%s (in %s) !", date, humanDuration(d)))
	default:
		return fmt.Sprintf("%s (in %s)", date, humanDuration(d))
	}
}

// ExpiryStatus classifies a secret for list colouring.
func ExpiryStatus(m azure.SecretMeta) Status {
	switch {
	case !m.Enabled:
		return StatusDim
	case m.Expires == nil:
		return StatusNormal
	case m.Expires.Before(time.Now()):
		return StatusError
	case m.Expires.Before(time.Now().Add(30 * 24 * time.Hour)):
		return StatusWarn
	default:
		return StatusNormal
	}
}

// ExpiryNote is the short right-hand note shown next to a secret in a list.
func ExpiryNote(m azure.SecretMeta) string {
	switch {
	case !m.Enabled:
		return "disabled"
	case m.Expires == nil:
		return ""
	case m.Expires.Before(time.Now()):
		return "expired"
	case m.Expires.Before(time.Now().Add(30 * 24 * time.Hour)):
		return "expires in " + humanDuration(time.Until(*m.Expires))
	default:
		return ""
	}
}

func ago(t time.Time) string { return humanDuration(time.Since(t)) + " ago" }

func humanDuration(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	switch {
	case d < time.Minute:
		return "moments"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return fmt.Sprintf("%dmo", int(d.Hours()/24/30))
	}
}
