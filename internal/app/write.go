package app

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
	"github.com/tuan-nguyenduc/kvx/internal/ui"
)

// writeKind is the operation a write flow will perform.
type writeKind int

const (
	writeNew     writeKind = iota // create a secret: name, value, confirm
	writeEdit                     // set a new value on an existing secret
	writeToggle                   // enable or disable a version
	writeRecover                  // restore a soft-deleted secret
	writeDelete                   // soft-delete a secret
)

// writeStep is where a flow has got to.
type writeStep int

const (
	stepName writeStep = iota
	stepValue
	stepConfirm
)

// writeFlow is an in-progress write. The value lives here only until the
// write completes or is cancelled, and is wiped either way.
type writeFlow struct {
	kind  writeKind
	step  writeStep
	name  string
	value string
	// enable is the state a toggle will set.
	enable bool
}

// wipe clears the secret value held by a flow.
func (w *writeFlow) wipe() { w.value = "" }

// startWrite begins a write flow, or explains why it cannot.
func (m Model) startWrite(kind writeKind) (tea.Model, tea.Cmd) {
	if !m.allowWrite {
		return m, notice("Read-only. Restart with --allow-write to change secrets.")
	}
	if m.vault.URI == "" {
		return m, notice("Pick a vault first.")
	}

	switch kind {
	case writeNew:
		m.flow = &writeFlow{kind: writeNew, step: stepName}
		m.dialog = ui.NewPrompt("New secret", "In vault "+m.vault.Name, "secret-name", false)
	case writeEdit:
		if m.detail.Empty() {
			return m, notice("Pick a secret first.")
		}
		m.flow = &writeFlow{kind: writeEdit, step: stepValue, name: m.detail.Meta().Name}
		m.dialog = ui.NewPrompt("New value", "For "+m.detail.Meta().Name+" in "+m.vault.Name, "value", true)
	case writeDelete:
		if m.detail.Empty() {
			return m, notice("Pick a secret first.")
		}
		name := m.detail.Meta().Name
		m.flow = &writeFlow{kind: writeDelete, step: stepConfirm, name: name}
		m.dialog = ui.NewConfirm("Delete secret?",
			fmt.Sprintf("Delete %s from vault %s?\n\nSoft delete keeps it recoverable with D until Key Vault purges it. "+
				"This does not purge.", ui.Sanitize(name), m.vault.Name))
		m.dialog.SetWidth(min(max(m.width-20, 32), 70))
	case writeToggle:
		if m.detail.Empty() {
			return m, notice("Pick a secret first.")
		}
		meta := m.detail.Meta()
		m.flow = &writeFlow{kind: writeToggle, step: stepConfirm, name: meta.Name, enable: !meta.Enabled}
		m.dialog = ui.NewConfirm(toggleTitle(meta.Enabled), toggleBody(meta, m.vault))
	}
	m.dialog.SetWidth(min(max(m.width-20, 32), 70))
	m.mode = modeDialog
	return m, nil
}

func toggleTitle(enabled bool) string {
	if enabled {
		return "Disable secret?"
	}
	return "Enable secret?"
}

func toggleBody(meta azure.SecretMeta, v azure.Vault) string {
	verb := "Disable"
	if !meta.Enabled {
		verb = "Enable"
	}
	return fmt.Sprintf("%s %s (version %s) in vault %s?", verb, meta.Name, shortVersion(meta.Version), v.Name)
}

func shortVersion(v string) string {
	if len(v) <= 8 {
		return v
	}
	return v[:8] + "…"
}

// handleDialogKey advances the active write flow.
func (m Model) handleDialogKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	dialog, cmd, result := m.dialog.Update(msg)
	m.dialog = dialog

	switch result {
	case ui.DialogOpen:
		return m, cmd

	case ui.DialogCancelled:
		m.flow.wipe()
		m.flow = nil
		m.mode = modeBrowse
		return m, notice("Cancelled. Nothing was changed.")

	case ui.DialogAccepted:
		return m.advanceWrite()
	}
	return m, cmd
}

// advanceWrite moves to the next step, or performs the write once confirmed.
func (m Model) advanceWrite() (tea.Model, tea.Cmd) {
	f := m.flow
	switch f.step {
	case stepName:
		name := strings.TrimSpace(m.dialog.Value())
		if name == "" {
			return m, notice("A secret needs a name.")
		}
		f.name = name
		f.step = stepValue
		m.dialog = ui.NewPrompt("New value", "For "+name+" in "+m.vault.Name, "value", true)
		m.dialog.SetWidth(min(max(m.width-20, 32), 70))
		return m, nil

	case stepValue:
		f.value = m.dialog.Value()
		if f.value == "" {
			return m, notice("A secret needs a value.")
		}
		f.step = stepConfirm
		// The confirmation names the vault and the secret, never the value.
		m.dialog = ui.NewConfirm("Write to Key Vault?",
			fmt.Sprintf("Set a new value for %s in vault %s (%s)?", f.name, m.vault.Name, m.vault.URI))
		m.dialog.SetWidth(min(max(m.width-20, 32), 70))
		return m, nil

	case stepConfirm:
		cmd := m.performWrite(*f)
		m.flow.wipe()
		m.flow = nil
		m.mode = modeBrowse
		m.loading++
		return m, cmd
	}
	return m, nil
}

// performWrite runs the confirmed change against Azure.
func (m Model) performWrite(f writeFlow) tea.Cmd {
	vaultURI, vaultName := m.vault.URI, m.vault.Name

	if f.kind == writeRecover {
		return m.recoverSelected(f.name)
	}

	if f.kind == writeDelete {
		vaultURI, vaultName := m.vault.URI, m.vault.Name
		return m.run(vaultURI, func(ctx context.Context) (tea.Msg, error) {
			err := m.client.DeleteSecret(ctx, vaultURI, f.name)
			return writeDoneMsg{
				vaultURI: vaultURI,
				name:     f.name,
				what:     fmt.Sprintf("Deleted %s from %s — press D to recover it", f.name, vaultName),
			}, err
		})
	}

	if f.kind == writeToggle {
		enable := f.enable
		version := m.detail.Meta().Version
		return m.run(vaultURI, func(ctx context.Context) (tea.Msg, error) {
			err := m.client.UpdateSecretProperties(ctx, vaultURI, f.name, version,
				azure.PropsUpdate{Enabled: &enable})
			return writeDoneMsg{vaultURI: vaultURI, name: f.name, what: toggleWord(enable) + " " + f.name}, err
		})
	}

	value := f.value
	return m.run(vaultURI, func(ctx context.Context) (tea.Msg, error) {
		_, err := m.client.SetSecret(ctx, vaultURI, f.name, value, azure.SetOptions{})
		return writeDoneMsg{
			vaultURI: vaultURI,
			name:     f.name,
			what:     fmt.Sprintf("Saved a new version of %s in %s", f.name, vaultName),
		}, err
	})
}

func toggleWord(enable bool) string {
	if enable {
		return "Enabled"
	}
	return "Disabled"
}
