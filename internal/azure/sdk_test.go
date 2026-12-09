package azure

import (
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azsecrets"
)

func TestResourceGroupFromID(t *testing.T) {
	for in, want := range map[string]string{
		"/subscriptions/abc/resourceGroups/rg-app-dev/providers/Microsoft.KeyVault/vaults/kv-app-dev": "rg-app-dev",
		"/subscriptions/abc/resourcegroups/rg-lower/providers/Microsoft.KeyVault/vaults/kv":           "rg-lower",
		"/subscriptions/abc":                "",
		"":                                  "",
		"/subscriptions/abc/resourceGroups": "",
	} {
		if got := resourceGroupFromID(in); got != want {
			t.Errorf("resourceGroupFromID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMetaFromProperties(t *testing.T) {
	updated := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	expires := updated.AddDate(0, 1, 0)
	disabled := false
	ct := "text/plain"
	id := azsecrets.ID("https://kv-app-dev.vault.azure.net/secrets/db-password/a1f9c0de")

	m := metaFromProperties(&azsecrets.SecretProperties{
		ID:          &id,
		ContentType: &ct,
		Tags:        map[string]*string{"owner": ptr("platform")},
		Attributes:  &azsecrets.SecretAttributes{Enabled: &disabled, Updated: &updated, Expires: &expires},
	})

	if m.Name != "db-password" || m.Version != "a1f9c0de" {
		t.Fatalf("name/version = %q/%q", m.Name, m.Version)
	}
	if m.Enabled {
		t.Error("Enabled should follow the attribute")
	}
	if m.ContentType != ct || m.Tags["owner"] != "platform" {
		t.Errorf("got %+v", m)
	}
	if !m.Updated.Equal(updated) || !m.Expires.Equal(expires) {
		t.Errorf("timestamps not mapped: %+v", m)
	}
}

func TestMetaFromPropertiesDefaultsToEnabled(t *testing.T) {
	// Key Vault omits the attribute when a secret is enabled.
	m := metaFromProperties(&azsecrets.SecretProperties{Attributes: &azsecrets.SecretAttributes{}})
	if !m.Enabled {
		t.Fatal("a secret with no Enabled attribute is enabled")
	}
	m = metaFromProperties(&azsecrets.SecretProperties{})
	if !m.Enabled {
		t.Fatal("a secret with no attributes at all is enabled")
	}
}

func TestDerefHelpers(t *testing.T) {
	if deref[string](nil) != "" {
		t.Error("nil string must deref to empty")
	}
	if got := deref(ptr("x")); got != "x" {
		t.Errorf("got %q", got)
	}
	if derefTags(nil) != nil {
		t.Error("no tags must stay nil")
	}
	if got := derefTags(map[string]*string{"a": ptr("1"), "b": nil}); got["a"] != "1" || got["b"] != "" {
		t.Errorf("got %+v", got)
	}
	in := map[string]string{"a": "1", "b": "2"}
	out := refTags(in)
	for k, v := range in {
		if out[k] == nil || *out[k] != v {
			t.Fatalf("refTags lost %q: %+v", k, out)
		}
	}
}

func ptr[T any](v T) *T { return &v }
