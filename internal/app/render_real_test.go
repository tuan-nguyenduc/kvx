package app

import (
	"context"
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// realisticClient mimics a real tenant: long vault names and a connection
// string long enough to wrap. The value here is fabricated.
type realisticClient struct{ *azure.Fake }

const realisticValue = "postgresql+asyncpg://dbadmin:fake-password@pg-example-dev-001.postgres.database.example.invalid:5432/app_agent"

func (realisticClient) ListVaults(context.Context, string) ([]azure.Vault, error) {
	return []azure.Vault{
		{Name: "kvexampledevaaa001", URI: "https://kvexampledevaaa001.vault.azure.net/", Location: "uaenorth", PublicNetworkAccess: "Disabled"},
		{Name: "kvplatformdevaaa001", URI: "https://kvplatformdevaaa001.vault.azure.net/", Location: "uaenorth", PublicNetworkAccess: "Disabled"},
		{Name: "kv-example-cert-dev-aaa", URI: "https://kv-example-cert-dev-aaa.vault.azure.net/", Location: "uaenorth"},
	}, nil
}

func (realisticClient) ListSecrets(context.Context, string) ([]azure.SecretMeta, error) {
	return []azure.SecretMeta{
		{Name: "admin-url", Version: "9c0e58bc", Enabled: true},
		{Name: "database-url", Version: "9c0e58bc", Enabled: true},
		{Name: "langfuse-redis-connection-string", Version: "aa11bb22", Enabled: true},
	}, nil
}

func (realisticClient) GetSecret(_ context.Context, _, name, _ string) (azure.SecretValue, error) {
	return azure.SecretValue{
		SecretMeta: azure.SecretMeta{Name: name, Version: "9c0e58bc", Enabled: true},
		Value:      realisticValue,
	}, nil
}

func TestRenderRealistic(t *testing.T) {
	if os.Getenv("KVX_SHOW") == "" {
		t.Skip("set KVX_SHOW=1")
	}
	d := newDriver(t, Options{Client: realisticClient{azure.NewFake()}, Subscription: "contoso-dev"})
	d.send(tea.WindowSizeMsg{Width: 150, Height: 24})
	d.key("tab")
	d.m.secretList.SelectName("database-url")
	d.m.showSelectedSecret()
	d.key("v")
	t.Log("\n" + d.m.View().Content)

	d.key("V")
	t.Log("\nfull-width value view:\n" + d.m.View().Content)
}
