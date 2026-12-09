// Package ui holds the Bubble Tea models and shared widgets for kvx.
package ui

import (
	"image/color"
	"os"

	"charm.land/lipgloss/v2"
)

// Theme holds the styles for one terminal background. Build it with
// NewTheme so it adapts to light and dark terminals and honours NO_COLOR.
type Theme struct {
	Title     lipgloss.Style
	Subtle    lipgloss.Style
	Pane      lipgloss.Style
	PaneFocus lipgloss.Style
	PaneTitle lipgloss.Style
	Selected  lipgloss.Style
	Match     lipgloss.Style
	Label     lipgloss.Style
	Warn      lipgloss.Style
	Error     lipgloss.Style
	Ok        lipgloss.Style
	Dim       lipgloss.Style
	Status    lipgloss.Style
}

// NoColor reports whether colour output is disabled, per no-color.org.
func NoColor() bool { return os.Getenv("NO_COLOR") != "" }

// NewTheme builds a theme for a dark or light terminal background.
func NewTheme(dark bool) Theme {
	c := lipgloss.LightDark(dark)
	plain := NoColor()

	// color picks a light/dark pair, or nothing at all under NO_COLOR.
	col := func(light, darkC string) color.Color {
		if plain {
			return nil
		}
		return c(lipgloss.Color(light), lipgloss.Color(darkC))
	}

	fg := func(s lipgloss.Style, cl color.Color) lipgloss.Style {
		if cl == nil {
			return s
		}
		return s.Foreground(cl)
	}

	accent := col("#5f00af", "#b57edc")
	muted := col("#6c6c6c", "#8a8a8a")
	warn := col("#af5f00", "#ffaf5f")
	bad := col("#af0000", "#ff5f5f")
	good := col("#008700", "#5fd75f")

	border := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	// Without colour the focused pane is marked by a heavier border instead.
	focused := lipgloss.NewStyle().Border(lipgloss.ThickBorder()).Padding(0, 1)
	if accent != nil {
		focused = border.BorderForeground(accent)
	}

	t := Theme{
		Title:     fg(lipgloss.NewStyle().Bold(true), accent),
		Subtle:    fg(lipgloss.NewStyle(), muted),
		Pane:      fg(border, muted),
		PaneFocus: focused,
		PaneTitle: fg(lipgloss.NewStyle().Bold(true), accent),
		Selected:  fg(lipgloss.NewStyle().Bold(true), accent),
		Match:     fg(lipgloss.NewStyle().Underline(true), accent),
		Label:     fg(lipgloss.NewStyle(), muted),
		Warn:      fg(lipgloss.NewStyle(), warn),
		Error:     fg(lipgloss.NewStyle(), bad),
		Ok:        fg(lipgloss.NewStyle(), good),
		Dim:       fg(lipgloss.NewStyle().Faint(true), muted),
		Status:    fg(lipgloss.NewStyle(), muted),
	}
	return t
}
