package app

import (
	"context"
	"sort"
	"sync"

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

// searchLoadedMsg carries the result of a fan-out across every vault.
type searchLoadedMsg struct {
	hits []searchHit
	// unreadable counts vaults that refused a list call, usually RBAC.
	unreadable int
}

// searchConcurrency bounds the parallel list calls so a tenant with many
// vaults doesn't open one connection per vault at once.
const searchConcurrency = 8

// searchAllVaults lists the secrets of every vault in the current
// subscription at once and collects them into one list. A vault that refuses
// is counted rather than failing the whole search: partial results are more
// useful than none.
func (m Model) searchAllVaults() tea.Cmd {
	vaults := append([]azure.Vault(nil), m.vaults...)
	client, timeout := m.client, m.timeout

	return func() tea.Msg {
		// One budget for the whole sweep, not per vault.
		ctx, cancel := context.WithTimeout(context.Background(), timeout*3)
		defer cancel()

		var (
			mu         sync.Mutex
			hits       []searchHit
			unreadable int
			wg         sync.WaitGroup
		)
		sem := make(chan struct{}, searchConcurrency)

		for _, v := range vaults {
			if v.URI == "" {
				continue
			}
			wg.Add(1)
			go func(v azure.Vault) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				secrets, err := client.ListSecrets(ctx, v.URI)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					unreadable++
					return
				}
				for _, s := range secrets {
					hits = append(hits, searchHit{vault: v, meta: s})
				}
			}(v)
		}
		wg.Wait()

		sort.Slice(hits, func(i, j int) bool {
			if hits[i].meta.Name != hits[j].meta.Name {
				return hits[i].meta.Name < hits[j].meta.Name
			}
			return hits[i].vault.Name < hits[j].vault.Name
		})
		return searchLoadedMsg{hits: hits, unreadable: unreadable}
	}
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
