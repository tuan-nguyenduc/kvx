package app

import "charm.land/bubbles/v2/key"

// KeyMap holds every global binding. Pane-local navigation and filtering live
// in the list widget.
type KeyMap struct {
	NextPane key.Binding
	PrevPane key.Binding
	Left     key.Binding
	Right    key.Binding
	Enter    key.Binding
	Reveal   key.Binding
	WideView key.Binding
	RawValue key.Binding
	Copy     key.Binding
	CopyName key.Binding
	History  key.Binding
	Search   key.Binding
	Deleted  key.Binding
	Remove   key.Binding
	New      key.Binding
	Edit     key.Binding
	Toggle   key.Binding
	Switch   key.Binding
	Refresh  key.Binding
	Help     key.Binding
	Quit     key.Binding
}

// DefaultKeyMap returns the bindings described in the README.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		NextPane: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next pane")),
		PrevPane: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "prev pane")),
		Left:     key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/h", "left")),
		Right:    key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("→/l", "right")),
		Enter:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open")),
		Reveal:   key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "reveal")),
		WideView: key.NewBinding(key.WithKeys("V"), key.WithHelp("V", "full-width value")),
		RawValue: key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "print value to copy")),
		Copy:     key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "copy value")),
		CopyName: key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy name")),
		History:  key.NewBinding(key.WithKeys("H"), key.WithHelp("H", "history")),
		Search:   key.NewBinding(key.WithKeys("F"), key.WithHelp("F", "find in all vaults")),
		Deleted:  key.NewBinding(key.WithKeys("D"), key.WithHelp("D", "deleted secrets")),
		Remove:   key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "delete secret")),
		New:      key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new secret")),
		Edit:     key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit value")),
		Toggle:   key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "toggle enabled")),
		Switch:   key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "switch subscription")),
		Refresh:  key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Help:     key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:     key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

// ShortHelp implements help.KeyMap.
func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.NextPane, k.Reveal, k.Copy, k.Search, k.Help, k.Quit}
}

// FullHelp implements help.KeyMap.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.NextPane, k.PrevPane, k.Left, k.Right, k.Enter},
		{k.Reveal, k.WideView, k.Copy, k.CopyName, k.History},
		{k.Search, k.Deleted},
		{k.New, k.Edit, k.Toggle, k.Remove},
		{k.Switch, k.Refresh, k.Help, k.Quit},
	}
}
