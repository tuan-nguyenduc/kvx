package app

import (
	"fmt"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/ui"
)

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// A dialog owns every key: a stray q must not quit mid-write.
	if m.mode == modeDialog {
		if msg.String() == "ctrl+c" {
			m.flow.wipe()
			m.detail.Clear()
			m.quitting = true
			return m, tea.Quit
		}
		return m.handleDialogKey(msg)
	}

	// The filter input owns every key while it has focus, except ctrl+c.
	filtering := m.focusedList() != nil && m.focusedList().Filtering()
	if key.Matches(msg, m.keys.Quit) && (!filtering || msg.String() == "ctrl+c") {
		m.detail.Clear() // never leave a value behind on quit
		m.quitting = true
		return m, tea.Quit
	}

	if m.mode == modeHistory {
		return m.handleHistoryKey(msg)
	}

	if m.mode == modeSearch {
		return m.handleSearchKey(msg)
	}

	if m.mode == modeDeleted {
		return m.handleDeletedKey(msg)
	}

	if m.mode == modeValue {
		// p prints the value to the terminal instead of leaving: for a value
		// wider than the screen it is the only way to copy it by hand.
		if key.Matches(msg, m.keys.RawValue) {
			return m, m.printValue()
		}
		// Any other key leaves, and the value is re-masked on the way out so
		// it is not left on screen behind the panes.
		m.mode = modeBrowse
		m.detail.Mask()
		m.layout()
		return m, nil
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
			return m, m.fetchValue(fetchReveal)
		}
		if m.detail.Revealed() {
			m.detail.Mask()
			return m, nil
		}
		m.revealValue()
		return m, nil

	case key.Matches(msg, m.keys.WideView):
		if m.detail.Empty() {
			return m, nil
		}
		if !m.detail.HasValue() {
			return m, m.fetchValue(fetchWide)
		}
		m.mode = modeValue
		m.layout()
		return m, nil

	case key.Matches(msg, m.keys.RawValue):
		if m.detail.Empty() {
			return m, nil
		}
		if !m.detail.HasValue() {
			return m, m.fetchValue(fetchPrint)
		}
		return m, m.printValue()

	case key.Matches(msg, m.keys.Copy):
		return m.copyValue()

	case key.Matches(msg, m.keys.CopyName):
		if it, ok := m.secretList.Selected(); ok {
			if m.clipboardWarn != "" {
				return m, tea.Batch(tea.SetClipboard(it.Name),
					warnNotice(m.clipboardWarn+" — select the name to copy it."))
			}
			return m, tea.Batch(tea.SetClipboard(it.Name), notice("Sent name "+it.Name+" to the clipboard."))
		}
		return m, nil

	case key.Matches(msg, m.keys.Switch):
		m.screen = screenSubscriptions
		m.detail.Clear()
		return m, nil

	case key.Matches(msg, m.keys.Refresh):
		return m.refresh()

	case key.Matches(msg, m.keys.New):
		return m.startWrite(writeNew)

	case key.Matches(msg, m.keys.Edit):
		return m.startWrite(writeEdit)

	case key.Matches(msg, m.keys.Toggle):
		return m.startWrite(writeToggle)

	case key.Matches(msg, m.keys.Remove):
		return m.startWrite(writeDelete)

	case key.Matches(msg, m.keys.Search):
		if len(m.vaults) == 0 {
			return m, nil
		}
		return m, m.beginSearch()

	case key.Matches(msg, m.keys.Deleted):
		if m.vault.URI == "" {
			return m, notice("Pick a vault first.")
		}
		m.deletedList.Reset()
		m.loading++
		return m, m.loadDeleted(m.vault.URI)

	case key.Matches(msg, m.keys.History):
		if m.detail.Empty() {
			return m, notice("Pick a secret first.")
		}
		m.loading++
		return m, m.loadVersions(m.vault.URI, m.detail.Meta().Name)
	}
	return m, nil
}

// handleSearchKey drives the cross-vault result list.
func (m Model) handleSearchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// esc leaves the search unless it is only clearing the filter.
	if msg.String() == "esc" && !m.searchList.Filtering() && m.searchList.FilterValue() == "" {
		m.mode = modeBrowse
		m.layout()
		return m, nil
	}

	var cmd tea.Cmd
	var consumed bool
	m.searchList, cmd, consumed = m.searchList.Update(msg)
	if consumed {
		return m, cmd
	}

	switch {
	case key.Matches(msg, m.keys.Enter):
		return m, m.openSearchHit()
	case key.Matches(msg, m.keys.Search):
		m.mode = modeBrowse
		m.layout()
		return m, nil
	}
	return m, nil
}

// handleHistoryKey drives the version history list.
func (m Model) handleHistoryKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var consumed bool
	m.versionList, cmd, consumed = m.versionList.Update(msg)
	if consumed {
		return m, cmd
	}

	switch {
	case msg.String() == "esc", key.Matches(msg, m.keys.History):
		m.mode = modeBrowse
		m.layout()
		return m, nil

	case key.Matches(msg, m.keys.Enter), key.Matches(msg, m.keys.Reveal):
		it, ok := m.versionList.Selected()
		if !ok {
			return m, nil
		}
		meta, ok := m.versionByRow(it.Name)
		if !ok {
			return m, nil
		}
		// Showing another version drops the value held for the current one.
		m.detail.SetMeta(meta)
		m.mode = modeBrowse
		m.focus = paneDetail
		m.layout()
		return m, m.fetchValue(fetchReveal)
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
		return m, tea.Batch(m.fetchValue(fetchCopy), notice("Fetching value — press c again to copy."))
	}
	// OSC 52 is fire-and-forget: the terminal may silently ignore it (browser
	// based Azure Bastion does). Never claim a copy that cannot be confirmed.
	// The sequence is sent either way: the warning is a guess, the copy is not.
	name := m.detail.Meta().Name
	cmds := []tea.Cmd{tea.SetClipboard(v)}
	// The sequence goes out either way: the warning is a guess from
	// $TERM_PROGRAM, so a wrong guess must never cost a working copy — and
	// the auto-clear still runs in case it did land.
	if m.clearAfter > 0 {
		cmds = append(cmds, tea.Tick(m.clearAfter, func(time.Time) tea.Msg { return clearClipboardMsg{} }))
	}
	if m.clipboardWarn != "" {
		cmds = append(cmds, warnNotice(m.clipboardWarn+" — press v, then select the value."))
		return m, tea.Batch(cmds...)
	}
	msg := "Sent " + name + " to the clipboard — press V if nothing pasted."
	if m.clearAfter > 0 {
		msg += fmt.Sprintf(" Clearing in %s.", m.clearAfter)
	}
	cmds = append(cmds, notice(msg))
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
	switch next {
	case paneSecrets:
		if m.focus == paneVaults {
			cmd = m.openSelectedVault()
		}
		// Landing on the secret list selects what it highlights, so v, c and
		// p act on something instead of silently doing nothing. When the vault
		// is still loading, secretsLoadedMsg does the same on arrival.
		m.showSelectedSecret()
	case paneDetail:
		m.showSelectedSecret()
		if m.detail.Empty() {
			next = m.focus // nothing to show; stay put
		}
	case paneVaults:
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
