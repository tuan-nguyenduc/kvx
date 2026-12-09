package app

import (
	"os"
	"testing"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// TestRenderDemo prints the demo screen when KVX_SHOW=1, so a human can eyeball
// the layout without a terminal. It asserts nothing beyond the view rendering.
func TestRenderDemo(t *testing.T) {
	if os.Getenv("KVX_SHOW") == "" {
		t.Skip("set KVX_SHOW=1 to print the demo screen")
	}
	d := browse(t)
	d.key("tab")
	d.key("v")
	t.Log("\n" + d.m.View().Content)
}

func TestRenderSearch(t *testing.T) {
	if os.Getenv("KVX_SHOW") == "" {
		t.Skip("set KVX_SHOW=1 to print the search screen")
	}
	d := newDriver(t, Options{Subscription: "contoso-dev"})
	d.key("F")
	for _, r := range "key" {
		d.key(string(r))
	}
	t.Log("\n" + d.m.View().Content)
}

func TestRenderSearchPartial(t *testing.T) {
	if os.Getenv("KVX_SHOW") == "" {
		t.Skip("set KVX_SHOW=1")
	}
	d := newDriver(t, Options{Subscription: "contoso-dev"})
	_ = d.m.beginSearch()
	d.m.addSearchResult(vaultSearchedMsg{
		vault:   azure.Vault{Name: "kv-app-dev", URI: "https://kv-app-dev.vault.azure.net/"},
		secrets: []azure.SecretMeta{{Name: "db-connection-string", Enabled: true}, {Name: "redis-primary-key", Enabled: true}},
	})
	t.Log("\n" + d.m.View().Content)
}

func TestRenderHistory(t *testing.T) {
	if os.Getenv("KVX_SHOW") == "" {
		t.Skip("set KVX_SHOW=1")
	}
	d := openHistory(t)
	t.Log("\n" + d.m.View().Content)
}
