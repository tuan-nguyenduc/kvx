package app

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
	"github.com/tuan-nguyenduc/kvx/internal/ui"
)

// deletedLoadedMsg carries the soft-deleted secrets of a vault.
type deletedLoadedMsg struct {
	vaultURI string
	deleted  []azure.DeletedSecret
}

// loadDeleted lists what can still be recovered from this vault.
func (m Model) loadDeleted(vaultURI string) tea.Cmd {
	return m.run(vaultURI, func(ctx context.Context) (tea.Msg, error) {
		d, err := m.client.ListDeletedSecrets(ctx, vaultURI)
		return deletedLoadedMsg{vaultURI: vaultURI, deleted: d}, err
	})
}

// setDeletedItems fills the list with what is recoverable, newest first by
// purge deadline so the most urgent is at the top.
func (m *Model) setDeletedItems() {
	items := make([]ui.ListItem, len(m.deleted))
	for i, d := range m.deleted {
		note := ""
		if d.Deleted != nil {
			note = "deleted " + ui.Ago(*d.Deleted)
		}
		status := ui.StatusDim
		if d.ScheduledPurge != nil {
			note += " · purged in " + ui.Until(*d.ScheduledPurge)
			status = ui.StatusWarn
		}
		items[i] = ui.ListItem{Name: d.Name, Note: note, Status: status}
	}
	m.deletedList.SetItems(items)
}

// recoverSelected restores the highlighted deleted secret.
func (m Model) recoverSelected(name string) tea.Cmd {
	vaultURI, vaultName := m.vault.URI, m.vault.Name
	return m.run(vaultURI, func(ctx context.Context) (tea.Msg, error) {
		err := m.client.RecoverDeletedSecret(ctx, vaultURI, name)
		return writeDoneMsg{
			vaultURI: vaultURI,
			name:     name,
			what:     fmt.Sprintf("Recovered %s in %s", name, vaultName),
		}, err
	})
}

// handleDeletedKey drives the deleted-secret list.
func (m Model) handleDeletedKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var consumed bool
	m.deletedList, cmd, consumed = m.deletedList.Update(msg)
	if consumed {
		return m, cmd
	}

	switch {
	case msg.String() == "esc", key.Matches(msg, m.keys.Deleted):
		m.mode = modeBrowse
		m.layout()
		return m, nil

	case key.Matches(msg, m.keys.Enter):
		it, ok := m.deletedList.Selected()
		if !ok {
			return m, nil
		}
		if !m.allowWrite {
			return m, notice("Read-only. Restart with --allow-write to recover secrets.")
		}
		m.flow = &writeFlow{kind: writeRecover, step: stepConfirm, name: it.Name}
		m.dialog = ui.NewConfirm("Recover secret?",
			fmt.Sprintf("Restore %s into vault %s?", it.Name, m.vault.Name))
		m.dialog.SetWidth(min(max(m.width-20, 32), 70))
		m.mode = modeDialog
		return m, nil
	}
	return m, nil
}
