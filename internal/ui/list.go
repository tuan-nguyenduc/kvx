package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Status drives how a list row is coloured.
type Status int

// Row statuses, in order of severity.
const (
	StatusNormal Status = iota
	StatusOk
	StatusWarn
	StatusError
	StatusDim
)

// ListItem is one row: a name, an optional right-hand note, and a status.
type ListItem struct {
	Name   string
	Note   string
	Status Status
}

// List is a filterable, scrollable single-column list. It is used for
// subscriptions, vaults, secrets and versions.
type List struct {
	Title      string
	Filterable bool

	items   []ListItem
	matches []Match
	cursor  int
	offset  int
	width   int
	height  int

	filter    textinput.Model
	filtering bool
}

// listKeys are the bindings a List handles itself.
var listKeys = struct {
	Up, Down, Top, Bottom, Filter, Clear key.Binding
}{
	Up:     key.NewBinding(key.WithKeys("up", "k", "ctrl+p"), key.WithHelp("↑/k", "up")),
	Down:   key.NewBinding(key.WithKeys("down", "j", "ctrl+n"), key.WithHelp("↓/j", "down")),
	Top:    key.NewBinding(key.WithKeys("home", "g")),
	Bottom: key.NewBinding(key.WithKeys("end", "G")),
	Filter: key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
	Clear:  key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear filter")),
}

// NewList builds an empty list.
func NewList(title string, filterable bool) List {
	ti := textinput.New()
	ti.Prompt = "/ "
	ti.Placeholder = "filter"
	ti.CharLimit = 64
	return List{Title: title, Filterable: filterable, filter: ti}
}

// SetItems replaces the contents, keeping the filter but resetting the cursor
// when the selection would fall out of range.
func (l *List) SetItems(items []ListItem) {
	l.items = items
	l.reFilter()
}

// Items returns the unfiltered items.
func (l *List) Items() []ListItem { return l.items }

// SetSize sets the inner size available for rows.
func (l *List) SetSize(w, h int) {
	l.width, l.height = w, h
	l.filter.SetWidth(max(w-2, 4))
	l.scrollIntoView()
}

// Len is the number of visible (filtered) rows.
func (l *List) Len() int { return len(l.matches) }

// Total is the number of rows before filtering.
func (l *List) Total() int { return len(l.items) }

// Filtering reports whether the filter input has focus.
func (l *List) Filtering() bool { return l.filtering }

// FilterValue is the current filter text.
func (l *List) FilterValue() string { return l.filter.Value() }

// Selected returns the highlighted item, if any.
func (l *List) Selected() (ListItem, bool) {
	if l.cursor < 0 || l.cursor >= len(l.matches) {
		return ListItem{}, false
	}
	// matches can be stale for an instant while SetItems re-filters.
	if idx := l.matches[l.cursor].Index; idx >= 0 && idx < len(l.items) {
		return l.items[idx], true
	}
	return ListItem{}, false
}

// SelectedIndex is the index of the highlighted item in the unfiltered
// slice passed to SetItems, or -1 when nothing is selected.
func (l *List) SelectedIndex() int {
	if l.cursor < 0 || l.cursor >= len(l.matches) {
		return -1
	}
	if idx := l.matches[l.cursor].Index; idx >= 0 && idx < len(l.items) {
		return idx
	}
	return -1
}

// SelectName moves the cursor to the named item if it is visible.
func (l *List) SelectName(name string) bool {
	for i, m := range l.matches {
		if l.items[m.Index].Name == name {
			l.cursor = i
			l.scrollIntoView()
			return true
		}
	}
	return false
}

// StartFiltering focuses the filter input, for a list that is opened in
// order to search it.
func (l *List) StartFiltering() tea.Cmd {
	if !l.Filterable {
		return nil
	}
	l.filtering = true
	return l.filter.Focus()
}

// Reset clears the filter and selection.
func (l *List) Reset() {
	l.filter.SetValue("")
	l.filtering = false
	l.filter.Blur()
	l.cursor, l.offset = 0, 0
	l.reFilter()
}

func (l *List) reFilter() {
	selected := ""
	if it, ok := l.Selected(); ok {
		selected = it.Name
	}
	names := make([]string, len(l.items))
	for i, it := range l.items {
		names[i] = it.Name
	}
	l.matches = Filter(l.filter.Value(), names)
	l.cursor = 0
	if selected != "" {
		l.SelectName(selected)
	}
	l.scrollIntoView()
}

func (l *List) scrollIntoView() {
	if l.height <= 0 {
		return
	}
	rows := l.rowCount()
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.cursor >= l.offset+rows {
		l.offset = l.cursor - rows + 1
	}
	if l.offset > len(l.matches)-rows {
		l.offset = len(l.matches) - rows
	}
	if l.offset < 0 {
		l.offset = 0
	}
}

// rowCount is how many item rows fit, leaving space for the filter line and
// the match counter.
func (l *List) rowCount() int {
	rows := l.height
	if l.Filterable {
		rows -= 2 // filter line + counter
	}
	return max(rows, 1)
}

// Update handles navigation and filtering keys. It returns true when the key
// was consumed, so the parent model can ignore it.
func (l List) Update(msg tea.Msg) (List, tea.Cmd, bool) {
	keyMsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return l, nil, false
	}

	if l.filtering {
		switch {
		case key.Matches(keyMsg, listKeys.Filter) && l.filter.Value() == "":
			// Habit from the other panes: / opens a filter that is already
			// open. Swallow it rather than searching for a literal slash,
			// which no Key Vault name can contain.
			return l, nil, true
		case key.Matches(keyMsg, listKeys.Clear):
			l.filter.SetValue("")
			l.filtering = false
			l.filter.Blur()
			l.reFilter()
			return l, nil, true
		case keyMsg.String() == "enter":
			l.filtering = false
			l.filter.Blur()
			return l, nil, true
		case key.Matches(keyMsg, listKeys.Up), key.Matches(keyMsg, listKeys.Down):
			// Let arrows move the selection even while typing; j/k must type.
			if s := keyMsg.String(); s == "up" || s == "down" || s == "ctrl+p" || s == "ctrl+n" {
				l.move(moveDelta(s))
				return l, nil, true
			}
		}
		var cmd tea.Cmd
		l.filter, cmd = l.filter.Update(msg)
		l.reFilter()
		return l, cmd, true
	}

	switch {
	case l.Filterable && key.Matches(keyMsg, listKeys.Filter):
		l.filtering = true
		return l, l.filter.Focus(), true
	case l.Filterable && key.Matches(keyMsg, listKeys.Clear) && l.filter.Value() != "":
		l.filter.SetValue("")
		l.reFilter()
		return l, nil, true
	case key.Matches(keyMsg, listKeys.Up):
		l.move(-1)
		return l, nil, true
	case key.Matches(keyMsg, listKeys.Down):
		l.move(1)
		return l, nil, true
	case key.Matches(keyMsg, listKeys.Top):
		l.cursor = 0
		l.scrollIntoView()
		return l, nil, true
	case key.Matches(keyMsg, listKeys.Bottom):
		l.cursor = len(l.matches) - 1
		l.scrollIntoView()
		return l, nil, true
	}
	return l, nil, false
}

func moveDelta(s string) int {
	if s == "up" || s == "ctrl+p" {
		return -1
	}
	return 1
}

func (l *List) move(d int) {
	if len(l.matches) == 0 {
		return
	}
	l.cursor = (l.cursor + d + len(l.matches)) % len(l.matches)
	l.scrollIntoView()
}

// View renders the rows, the filter line and the match counter.
func (l List) View(t Theme) string {
	var b strings.Builder
	if l.Filterable {
		if l.filtering || l.filter.Value() != "" {
			b.WriteString(l.filter.View())
		} else {
			b.WriteString(t.Dim.Render("/ filter"))
		}
		b.WriteByte('\n')
	}

	rows := l.rowCount()
	for i := 0; i < rows; i++ {
		idx := l.offset + i
		if idx >= len(l.matches) {
			b.WriteByte('\n')
			continue
		}
		b.WriteString(l.renderRow(t, idx, idx == l.cursor))
		b.WriteByte('\n')
	}

	if l.Filterable {
		counter := fmt.Sprintf("%d/%d", len(l.matches), len(l.items))
		if l.filter.Value() != "" {
			counter += " match"
		}
		b.WriteString(t.Dim.Render(counter))
	}
	return strings.TrimRight(b.String(), "\n")
}

func (l List) renderRow(t Theme, idx int, selected bool) string {
	m := l.matches[idx]
	item := l.items[m.Index]

	style := lipgloss.NewStyle()
	switch item.Status {
	case StatusWarn:
		style = t.Warn
	case StatusError:
		style = t.Error
	case StatusOk:
		style = t.Ok
	case StatusDim:
		style = t.Dim
	case StatusNormal:
	}

	cursor := "  "
	if selected {
		cursor = t.Selected.Render("› ")
		if item.Status == StatusNormal {
			style = t.Selected
		} else {
			style = style.Bold(true)
		}
	}

	safe := Sanitize(item.Name)
	name := Highlight(safe, m.Positions, func(s string) string { return t.Match.Render(s) })
	if len(m.Positions) == 0 || safe != item.Name {
		// Highlight positions index the raw name; drop them if escaping moved
		// the characters around.
		name = style.Render(safe)
	}

	// The note is the first thing to go when space is tight: a half-written
	// note reads worse than none at all.
	line := cursor + name
	if note := Sanitize(item.Note); note != "" && lipgloss.Width(line)+1+len([]rune(note)) <= l.width {
		line += " " + t.Dim.Render(note)
	}
	return truncate(line, l.width)
}

// truncate cuts a styled line to w display columns without breaking escape
// sequences or wrapping onto a second line.
func truncate(s string, w int) string {
	if w <= 0 || lipgloss.Width(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}
