package app

import (
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/ui"
)

// ClipboardClearAfter is how long a copied value is left in the clipboard
// before kvx asks the terminal to clear it. Zero disables clearing.
var ClipboardClearAfter = 30 * time.Second

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// The filter input owns every key while it has focus, except ctrl+c.
	filtering := m.focusedList() != nil && m.focusedList().Filtering()
	if key.Matches(msg, m.keys.Quit) && (!filtering || msg.String() == "ctrl+c") {
		m.detail.Clear() // never leave a value behind on quit
		m.quitting = true
		return m, tea.Quit
	}

	if m.showHelp && !filtering {
		m.showHelp = false
		if msg.String() == "?" || msg.String() == "esc" {
			return m, nil
		}
	}

	if m.screen == screenSubscriptions {
		return m.handleSubscriptionKey(msg)
	}
	return m.handleMainKey(msg)
}

func (m Model) handleSubscriptionKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var consumed bool
	m.subList, cmd, consumed = m.subList.Update(msg)
	if consumed {
		return m, cmd
	}
	if key.Matches(msg, m.keys.Enter) {
		it, ok := m.subList.Selected()
		if !ok {
			return m, nil
		}
		for _, s := range m.subs {
			if s.Name == it.Name {
				return m.selectSubscription(s)
			}
		}
	}
	return m, nil
}

func (m Model) handleMainKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Give the focused list first refusal: it handles navigation and filtering.
	if l := m.focusedList(); l != nil {
		updated, cmd, consumed := l.Update(msg)
		*l = updated
		if consumed {
			if m.focus == paneSecrets {
				m.showSelectedSecret()
			}
			return m, cmd
		}
	}

	switch {
	case key.Matches(msg, m.keys.Help):
		m.showHelp = !m.showHelp
		return m, nil

	case key.Matches(msg, m.keys.NextPane), key.Matches(msg, m.keys.Right):
		return m.movePane(1)

	case key.Matches(msg, m.keys.PrevPane), key.Matches(msg, m.keys.Left):
		return m.movePane(-1)

	case key.Matches(msg, m.keys.Enter):
		switch m.focus {
		case paneVaults:
			cmd := m.openSelectedVault()
			m.focus = paneSecrets
			m.layout()
			return m, cmd
		case paneSecrets:
			m.showSelectedSecret()
			m.focus = paneDetail
			m.layout()
			return m, nil
		case paneDetail:
			return m, nil
		}

	case key.Matches(msg, m.keys.Reveal):
		if m.detail.Empty() {
			return m, nil
		}
		if !m.detail.HasValue() {
			return m, m.fetchValue()
		}
		m.detail.ToggleReveal()
		return m, nil

	case key.Matches(msg, m.keys.Copy):
		return m.copyValue()

	case key.Matches(msg, m.keys.CopyName):
		if it, ok := m.secretList.Selected(); ok {
			return m, tea.Batch(tea.SetClipboard(it.Name), notice("Copied name "+it.Name))
		}
		return m, nil

	case key.Matches(msg, m.keys.Switch):
		m.screen = screenSubscriptions
		m.detail.Clear()
		return m, nil

	case key.Matches(msg, m.keys.Refresh):
		return m.refresh()

	case key.Matches(msg, m.keys.New), key.Matches(msg, m.keys.Edit), key.Matches(msg, m.keys.Toggle):
		if !m.allowWrite {
			return m, notice("Read-only. Restart with --allow-write to change secrets.")
		}
		return m, notice("Write actions arrive in the next release.")

	case key.Matches(msg, m.keys.History):
		return m, notice("Version history arrives in the next release.")
	}
	return m, nil
}

// copyValue copies the selected secret's value, fetching it first if needed.
func (m Model) copyValue() (tea.Model, tea.Cmd) {
	if m.detail.Empty() {
		return m, nil
	}
	v, ok := m.detail.Value()
	if !ok {
		// Fetch, then the user presses c again: copying must be deliberate.
		return m, tea.Batch(m.fetchValue(), notice("Fetching value — press c again to copy."))
	}
	cmds := []tea.Cmd{tea.SetClipboard(v), notice("Copied " + m.detail.Meta().Name + " to the clipboard.")}
	if ClipboardClearAfter > 0 {
		cmds = append(cmds, tea.Tick(ClipboardClearAfter, func(time.Time) tea.Msg { return clearClipboardMsg{} }))
	}
	return m, tea.Batch(cmds...)
}

func (m Model) refresh() (tea.Model, tea.Cmd) {
	m.diag = nil
	switch m.focus {
	case paneVaults:
		m.loading++
		return m, m.loadVaults(m.sub.ID)
	case paneSecrets, paneDetail:
		if m.vault.URI == "" {
			return m, nil
		}
		m.detail.Clear()
		m.loading++
		return m, m.loadSecrets(m.vault.URI)
	}
	return m, nil
}

func (m Model) movePane(d int) (tea.Model, tea.Cmd) {
	next := pane(int(m.focus) + d)
	if next < paneVaults {
		next = paneDetail
	}
	if next > paneDetail {
		next = paneVaults
	}

	var cmd tea.Cmd
	switch {
	case m.focus == paneVaults && next == paneSecrets:
		cmd = m.openSelectedVault()
	case next == paneDetail:
		m.showSelectedSecret()
		if m.detail.Empty() {
			next = m.focus // nothing to show; stay put
		}
	}
	m.focus = next
	m.layout()
	return m, cmd
}

// focusedList returns the list that currently has focus, or nil when focus is
// on the detail pane.
func (m *Model) focusedList() *ui.List {
	if m.screen == screenSubscriptions {
		return &m.subList
	}
	switch m.focus {
	case paneVaults:
		return &m.vaultList
	case paneSecrets:
		return &m.secretList
	case paneDetail:
		return nil
	}
	return nil
}
