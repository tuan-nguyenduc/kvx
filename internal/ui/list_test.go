package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func press(s string) tea.KeyPressMsg {
	switch s {
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	default:
		r := []rune(s)[0]
		return tea.KeyPressMsg{Code: r, Text: s}
	}
}

func testList() List {
	l := NewList("Secrets", true)
	items := make([]ListItem, 0, len(secrets))
	for _, n := range secrets {
		items = append(items, ListItem{Name: n})
	}
	l.SetItems(items)
	l.SetSize(40, 10)
	return l
}

func send(l List, keys ...string) List {
	for _, k := range keys {
		l, _, _ = l.Update(press(k))
	}
	return l
}

func selName(t *testing.T, l List) string {
	t.Helper()
	it, ok := l.Selected()
	if !ok {
		return ""
	}
	return it.Name
}

func TestListNavigationWraps(t *testing.T) {
	l := testList()
	if got := selName(t, l); got != secrets[0] {
		t.Fatalf("first item should be selected, got %q", got)
	}
	l = send(l, "down", "down")
	if got := selName(t, l); got != secrets[2] {
		t.Fatalf("got %q", got)
	}
	l = send(l, "up", "up", "up")
	if got := selName(t, l); got != secrets[len(secrets)-1] {
		t.Fatalf("up from the top should wrap, got %q", got)
	}
}

func TestListJKNavigate(t *testing.T) {
	l := send(testList(), "j")
	if got := selName(t, l); got != secrets[1] {
		t.Fatalf("j should move down, got %q", got)
	}
	l = send(l, "k")
	if got := selName(t, l); got != secrets[0] {
		t.Fatalf("k should move up, got %q", got)
	}
}

func TestListFilterTypingAndEscape(t *testing.T) {
	l := send(testList(), "/")
	if !l.Filtering() {
		t.Fatal("/ should focus the filter")
	}
	l = send(l, "d", "b", "c")
	if l.FilterValue() != "dbc" {
		t.Fatalf("filter = %q", l.FilterValue())
	}
	if l.Len() != 1 || selName(t, l) != "db-connection-string" {
		t.Fatalf("filter matched %d items (%q)", l.Len(), selName(t, l))
	}

	l = send(l, "esc")
	if l.Filtering() || l.FilterValue() != "" {
		t.Fatal("esc should clear and leave the filter")
	}
	if l.Len() != len(secrets) {
		t.Fatalf("all items should return, got %d", l.Len())
	}
}

func TestListJKTypeIntoFilterButArrowsNavigate(t *testing.T) {
	l := send(testList(), "/", "k")
	if l.FilterValue() != "k" {
		t.Fatalf("k should type while filtering, got %q", l.FilterValue())
	}
	l = send(testList(), "/", "d", "down")
	if l.FilterValue() != "d" {
		t.Fatalf("arrows must not type, got %q", l.FilterValue())
	}
}

func TestListEnterLeavesFilterKeepingIt(t *testing.T) {
	l := send(testList(), "/", "d", "b", "enter")
	if l.Filtering() {
		t.Fatal("enter should leave the filter input")
	}
	if l.FilterValue() != "db" || l.Len() != 2 {
		t.Fatalf("filter %q matched %d", l.FilterValue(), l.Len())
	}
}

func TestListKeepsSelectionAcrossSetItems(t *testing.T) {
	l := send(testList(), "down", "down")
	want := selName(t, l)
	items := l.Items()
	l.SetItems(items)
	if got := selName(t, l); got != want {
		t.Fatalf("selection moved from %q to %q on refresh", want, got)
	}
}

func TestListHandlesEmptyItems(t *testing.T) {
	l := NewList("Empty", true)
	l.SetSize(20, 6)
	if _, ok := l.Selected(); ok {
		t.Fatal("an empty list has no selection")
	}
	l = send(l, "down", "up", "/", "x")
	if _, ok := l.Selected(); ok {
		t.Fatal("still no selection")
	}
	if !strings.Contains(l.View(NewTheme(true)), "0/0") {
		t.Fatal("the counter should show 0/0")
	}
}

func TestListScrollsToKeepCursorVisible(t *testing.T) {
	l := NewList("Many", false)
	items := make([]ListItem, 50)
	for i := range items {
		items[i] = ListItem{Name: string(rune('a'+i%26)) + "-item"}
	}
	l.SetItems(items)
	l.SetSize(30, 6)
	for i := 0; i < 20; i++ {
		l = send(l, "down")
	}
	it, _ := l.Selected()
	if !strings.Contains(l.View(NewTheme(true)), it.Name) {
		t.Fatal("the selected row must stay on screen")
	}
}

func TestListViewTruncatesLongRows(t *testing.T) {
	l := NewList("Wide", false)
	l.SetItems([]ListItem{{Name: strings.Repeat("x", 200), Note: "note"}})
	l.SetSize(20, 4)
	for _, line := range strings.Split(l.View(NewTheme(true)), "\n") {
		if w := lipgloss.Width(line); w > 20 {
			t.Fatalf("row longer than the pane: %d cols", w)
		}
	}
}

func TestListSelectName(t *testing.T) {
	l := testList()
	if !l.SelectName("redis-primary-key") {
		t.Fatal("should find the item")
	}
	if selName(t, l) != "redis-primary-key" {
		t.Fatal("cursor should move to it")
	}
	if l.SelectName("nope") {
		t.Fatal("unknown names return false")
	}
}

func TestListDropsNoteRatherThanTruncatingIt(t *testing.T) {
	l := NewList("Vaults", false)
	l.SetItems([]ListItem{{Name: "kv-data-dev", Note: "private"}})

	// Wide enough for both.
	l.SetSize(30, 4)
	if !strings.Contains(l.View(NewTheme(true)), "private") {
		t.Fatal("the note should show when it fits")
	}

	// Only wide enough for the name: the note goes, not half of it.
	l.SetSize(15, 4)
	view := l.View(NewTheme(true))
	if !strings.Contains(view, "kv-data-dev") {
		t.Fatalf("the name must survive:\n%s", view)
	}
	if strings.Contains(view, "priv") {
		t.Fatalf("a partial note should not be rendered:\n%s", view)
	}
}

func TestSlashIsIgnoredWhenTheFilterIsAlreadyOpenAndEmpty(t *testing.T) {
	l := testList()
	l.StartFiltering()

	l = send(l, "/")
	if l.FilterValue() != "" {
		t.Fatalf("a reflex / should not be typed into an open empty filter, got %q", l.FilterValue())
	}
	if l.Len() != len(secrets) {
		t.Fatalf("nothing should have been filtered out, got %d", l.Len())
	}

	// Once there is text, / is an ordinary character again.
	l = send(l, "d", "/")
	if l.FilterValue() != "d/" {
		t.Fatalf("filter = %q", l.FilterValue())
	}
}
