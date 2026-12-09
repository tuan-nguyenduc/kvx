package app

import (
	"context"
	"sort"

	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
	"github.com/tuan-nguyenduc/kvx/internal/ui"
)

// searchHit is one secret found in one vault. Only metadata is held; values
// are never fetched by a search.
type searchHit struct {
	vault azure.Vault
	meta  azure.SecretMeta
}

// vaultSearchedMsg is one vault's contribution to a search. Each vault
// reports on its own, so a vault that is slow or unreachable delays only its
// own results and never the ones already on screen.
type vaultSearchedMsg struct {
	vault   azure.Vault
	secrets []azure.SecretMeta
	err     error
}

// searchAllVaults starts one list call per vault. Bubble Tea runs the
// commands concurrently, so results stream in as each vault answers rather
// than waiting for the slowest.
//
// ponytail: unbounded fan-out, one call per vault. Add a semaphore if a
// tenant has enough vaults to hit ARM throttling.
func (m Model) searchAllVaults() tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(m.vaults))
	for _, v := range m.vaults {
		if v.URI == "" {
			continue
		}
		cmds = append(cmds, m.searchOneVault(v))
	}
	return tea.Batch(cmds...)
}

// searchOneVault lists a single vault under its own timeout, so one
// unreachable vault cannot consume the budget of the others.
func (m Model) searchOneVault(v azure.Vault) tea.Cmd {
	client, timeout := m.client, m.timeout
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		secrets, err := client.ListSecrets(ctx, v.URI)
		return vaultSearchedMsg{vault: v, secrets: secrets, err: err}
	}
}

// addSearchResult folds one vault's answer into the result list, keeping it
// sorted so rows do not jump around as later vaults arrive.
func (m *Model) addSearchResult(msg vaultSearchedMsg) {
	m.searchPending--
	if msg.err != nil {
		m.searchUnreadable++
		return
	}
	for _, s := range msg.secrets {
		m.searchHits = append(m.searchHits, searchHit{vault: msg.vault, meta: s})
	}
	sort.Slice(m.searchHits, func(i, j int) bool {
		if m.searchHits[i].meta.Name != m.searchHits[j].meta.Name {
			return m.searchHits[i].meta.Name < m.searchHits[j].meta.Name
		}
		return m.searchHits[i].vault.Name < m.searchHits[j].vault.Name
	})
	m.setSearchItems()
}

// beginSearch clears the previous results and starts a new sweep.
func (m *Model) beginSearch() tea.Cmd {
	m.searchHits = nil
	m.searchUnreadable = 0
	m.searchPending = 0
	for _, v := range m.vaults {
		if v.URI != "" {
			m.searchPending++
		}
	}
	m.searchList.Reset()
	m.searchList.SetItems(nil)
	m.mode = modeSearch
	m.layout()
	return tea.Batch(m.searchAllVaults(), m.searchList.StartFiltering())
}

// setSearchItems fills the search list. The secret name is the filterable
// text; the vault is shown alongside it.
func (m *Model) setSearchItems() {
	items := make([]ui.ListItem, len(m.searchHits))
	for i, h := range m.searchHits {
		note := h.vault.Name
		if n := ui.ExpiryNote(h.meta); n != "" {
			note += " · " + n
		}
		items[i] = ui.ListItem{Name: h.meta.Name, Note: note, Status: ui.ExpiryStatus(h.meta)}
	}
	m.searchList.SetItems(items)
}

// openSearchHit jumps to the highlighted result: switch vault if needed, then
// select that secret once its vault's list arrives.
func (m *Model) openSearchHit() tea.Cmd {
	idx := m.searchList.SelectedIndex()
	if idx < 0 || idx >= len(m.searchHits) {
		return nil
	}
	hit := m.searchHits[idx]

	m.mode = modeBrowse
	m.focus = paneSecrets
	m.detail.Clear()

	if hit.vault.URI == m.vault.URI {
		m.secretList.SelectName(hit.meta.Name)
		m.showSelectedSecret()
		m.layout()
		return nil
	}

	// Different vault: load it, then select the secret when it arrives.
	m.vault = hit.vault
	m.vaultList.SelectName(hit.vault.Name)
	m.secrets = nil
	m.secretList.Reset()
	m.secretList.SetItems(nil)
	m.wantSecret = hit.meta.Name
	m.loading++
	m.layout()
	return m.loadSecrets(hit.vault.URI)
}
