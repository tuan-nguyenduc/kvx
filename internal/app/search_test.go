package app

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// search opens the cross-vault search in contoso-dev, which has two vaults.
func search(t *testing.T, o Options) *driver {
	t.Helper()
	o.Subscription = "contoso-dev"
	d := newDriver(t, o)
	d.key("F")
	if d.m.mode != modeSearch {
		t.Fatalf("F should open the search, mode = %v", d.m.mode)
	}
	return d
}

func TestSearchSpansEveryVaultInTheSubscription(t *testing.T) {
	d := search(t, Options{})

	// kv-app-dev and kv-data-dev both contribute.
	d.assertContains("db-connection-string", "warehouse-password")

	vaults := map[string]bool{}
	for _, h := range d.m.searchHits {
		vaults[h.vault.Name] = true
	}
	if !vaults["kv-app-dev"] || !vaults["kv-data-dev"] {
		t.Fatalf("search covered only %v", vaults)
	}
}

func TestSearchShowsWhichVaultEachSecretIsIn(t *testing.T) {
	d := search(t, Options{})
	view := d.view()
	if !strings.Contains(view, "kv-data-dev") {
		t.Fatalf("each result should name its vault:\n%s", view)
	}
}

func TestSearchFiltersAcrossVaults(t *testing.T) {
	d := search(t, Options{})
	for _, r := range "wareh" {
		d.key(string(r))
	}
	d.assertContains("warehouse-password")
	d.assertNotContains("db-connection-string")
}

func TestSearchOpensTheSecretInItsOwnVault(t *testing.T) {
	d := search(t, Options{})
	for _, r := range "wareh" {
		d.key(string(r))
	}
	d.key("enter") // leave the filter
	d.key("enter") // open the hit

	if d.m.mode != modeBrowse {
		t.Fatal("opening a result should return to browsing")
	}
	if d.m.vault.Name != "kv-data-dev" {
		t.Fatalf("should have switched vault, got %q", d.m.vault.Name)
	}
	if got := d.m.detail.Meta().Name; got != "warehouse-password" {
		t.Fatalf("detail shows %q", got)
	}
}

func TestSearchNeverFetchesValues(t *testing.T) {
	d := search(t, Options{})
	for _, value := range allFakeValues(t) {
		if value != "" && strings.Contains(d.view(), value) {
			t.Fatalf("search must list names only, leaked %q", value)
		}
	}
	if d.m.detail.HasValue() {
		t.Fatal("a search must not load any value")
	}
}

func TestSearchReportsUnreadableVaults(t *testing.T) {
	d := search(t, Options{Client: oneVaultForbidden{Fake: azure.NewFake()}})
	// The readable vault still returns results.
	d.assertContains("db-connection-string")
	d.assertContains("could not be listed")
}

// oneVaultForbidden refuses exactly one vault, as RBAC does in a real tenant.
type oneVaultForbidden struct{ *azure.Fake }

func (o oneVaultForbidden) ListSecrets(ctx context.Context, uri string) ([]azure.SecretMeta, error) {
	if strings.Contains(uri, "kv-data-dev") {
		return nil, &azcore.ResponseError{StatusCode: 403, RawResponse: &http.Response{StatusCode: 403}}
	}
	return o.Fake.ListSecrets(ctx, uri)
}

func TestSearchClosesWithEscape(t *testing.T) {
	d := search(t, Options{})
	d.key("esc") // leaves the focused filter
	d.key("esc") // closes the search
	if d.m.mode != modeBrowse {
		t.Fatal("esc should close the search")
	}
}

func TestSearchClosesWithFWhenNotTyping(t *testing.T) {
	d := search(t, Options{})
	d.key("esc") // stop filtering; F is a command again
	d.key("F")
	if d.m.mode != modeBrowse {
		t.Fatal("F should close the search once the filter is not focused")
	}
}

func TestSearchEscapeClearsFilterBeforeClosing(t *testing.T) {
	d := search(t, Options{})
	d.key("d")
	d.key("esc") // clears the filter
	if d.m.mode != modeSearch {
		t.Fatal("the first esc should only clear the filter")
	}
	d.key("esc") // now closes
	if d.m.mode != modeBrowse {
		t.Fatal("the second esc should close the search")
	}
}

func TestSearchOpensReadyToType(t *testing.T) {
	d := search(t, Options{})
	if !d.m.searchList.Filtering() {
		t.Fatal("the filter should be focused when the search opens")
	}
	// Typing goes straight into the filter, no / needed.
	for _, r := range "wareh" {
		d.key(string(r))
	}
	if d.m.searchList.FilterValue() != "wareh" {
		t.Fatalf("filter = %q", d.m.searchList.FilterValue())
	}
	d.assertContains("warehouse-password")
	d.assertNotContains("db-connection-string")
}

// hangingVault never answers for one vault, as an unreachable private
// endpoint behaves: the call sits until its context expires.
type hangingVault struct {
	*azure.Fake
	hangs string
}

func (h hangingVault) ListSecrets(ctx context.Context, uri string) ([]azure.SecretMeta, error) {
	if strings.Contains(uri, h.hangs) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return h.Fake.ListSecrets(ctx, uri)
}

func TestSearchShowsResultsWhileAVaultIsStillHanging(t *testing.T) {
	d := newDriver(t, Options{
		Client:       hangingVault{Fake: azure.NewFake(), hangs: "kv-data-dev"},
		Subscription: "contoso-dev",
	})

	// Start the search but deliver only the vault that answers.
	cmd := d.m.beginSearch()
	d.m.addSearchResult(vaultSearchedMsg{
		vault:   azure.Vault{Name: "kv-app-dev", URI: "https://kv-app-dev.vault.azure.net/"},
		secrets: []azure.SecretMeta{{Name: "db-connection-string", Enabled: true}},
	})
	_ = cmd

	// The reachable vault's secrets are usable now, before the other replies.
	d.assertContains("db-connection-string")
	if d.m.searchPending != 1 {
		t.Fatalf("one vault should still be outstanding, got %d", d.m.searchPending)
	}
	d.assertContains("still answering")
}

func TestSearchPerVaultTimeoutDoesNotBlockTheRest(t *testing.T) {
	// A hanging vault must not stop the search from completing: each vault
	// runs under its own timeout.
	d := newDriver(t, Options{
		Client:       hangingVault{Fake: azure.NewFake(), hangs: "kv-data-dev"},
		Subscription: "contoso-dev",
		Timeout:      50 * time.Millisecond,
	})
	d.key("F")

	if d.m.searchPending != 0 {
		t.Fatalf("every vault should have reported, %d outstanding", d.m.searchPending)
	}
	d.assertContains("db-connection-string") // the reachable vault
	d.assertContains("could not be listed")  // the hanging one
	if d.m.searchUnreadable != 1 {
		t.Fatalf("unreadable = %d, want 1", d.m.searchUnreadable)
	}
}

func TestLateVaultAnswerAfterClosingIsIgnored(t *testing.T) {
	d := search(t, Options{})
	d.key("esc")
	d.key("esc") // back to browsing
	before := len(d.m.searchHits)

	d.send(vaultSearchedMsg{
		vault:   azure.Vault{Name: "kv-late", URI: "https://kv-late.vault.azure.net/"},
		secrets: []azure.SecretMeta{{Name: "late-secret", Enabled: true}},
	})
	if len(d.m.searchHits) != before {
		t.Fatal("a vault answering after the search closed must be ignored")
	}
	d.assertNotContains("late-secret")
}
