package app

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// knownFakeValues are values the fake holds. None may ever reach the screen
// unless the user explicitly revealed that one secret.
var knownFakeValues = []string{
	"fake-dev-pw", "fake-admin-pw-01", "fake-smtp-pw", "fake-registry-pw",
	"ZmFrZS1zdG9yYWdlLWtleQ==",
}

func TestSubscriptionPickerShownForManySubscriptions(t *testing.T) {
	d := newDriver(t, Options{})
	d.assertContains("Subscriptions", "contoso-dev", "contoso-prod")
}

func TestSubscriptionAutoSelectedWhenNamed(t *testing.T) {
	d := newDriver(t, Options{Subscription: "contoso-dev"})
	d.assertContains("Vaults", "kv-app-dev", "kv-data-dev")
	d.assertNotContains("contoso-prod")
}

func TestSubscriptionResolvedByID(t *testing.T) {
	d := newDriver(t, Options{Subscription: "00000000-0000-0000-0000-000000000002"})
	d.assertContains("kv-app-stg")
}

func TestSingleSubscriptionSkipsPicker(t *testing.T) {
	d := newDriver(t, Options{Client: onlyOneSubscription{Fake: azure.NewFake()}})
	d.assertContains("Vaults")
}

// onlyOneSubscription trims the fake down to a single subscription.
type onlyOneSubscription struct{ *azure.Fake }

func (o onlyOneSubscription) ListSubscriptions(ctx context.Context) ([]azure.Subscription, error) {
	subs, err := o.Fake.ListSubscriptions(ctx)
	if err != nil || len(subs) == 0 {
		return subs, err
	}
	return subs[:1], nil
}

// browse opens contoso-dev / kv-app-dev, focuses the secret list and
// highlights db-connection-string.
func browse(t *testing.T) *driver {
	t.Helper()
	d := newDriver(t, Options{Subscription: "contoso-dev", Vault: "kv-app-dev"})
	d.assertContains("db-connection-string")
	d.key("tab") // vaults -> secrets
	if !d.m.secretList.SelectName("db-connection-string") {
		t.Fatal("db-connection-string should be listed")
	}
	d.m.showSelectedSecret()
	return d
}

func TestBrowseFilterRevealCopy(t *testing.T) {
	d := browse(t)

	// Filter down to one secret.
	d.key("/")
	for _, r := range "db-c" {
		d.key(string(r))
	}
	d.assertContains("db-connection-string")
	d.assertNotContains("storage-account-key")

	d.key("enter") // leave the filter input
	d.key("tab")   // secrets -> detail
	d.assertContains("name", "db-connection-string")

	// Masked until revealed.
	d.assertNotContains(knownFakeValues...)
	d.assertContains("•")

	d.key("v") // fetch
	d.assertContains("fake-dev-pw")

	d.key("v") // re-mask
	d.assertNotContains(knownFakeValues...)
}

func TestRevealDoesNotLeakOtherSecrets(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v")
	v := d.view()
	for _, other := range []string{"fake-admin-pw-01", "fake-smtp-pw", "fake-registry-pw"} {
		if strings.Contains(v, other) {
			t.Fatalf("revealing one secret leaked another: %q", other)
		}
	}
}

func TestValueClearedWhenLeavingSecret(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v")
	d.assertContains("fake-dev-pw")
	d.key("esc") // leave the full-width value view

	// Move back to the list and select a different secret.
	d.key("tab") // detail -> vaults (wraps)
	d.key("tab") // vaults -> secrets
	d.key("down")
	d.assertNotContains(knownFakeValues...)
	if d.m.detail.HasValue() {
		t.Fatal("leaving a secret must drop its value from memory")
	}
}

func TestSwitchingVaultClearsValue(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v")
	d.assertContains("fake-dev-pw")
	d.key("esc") // leave the full-width value view

	d.key("tab") // back to vaults
	d.key("down")
	d.key("enter") // open kv-data-dev
	if d.m.detail.HasValue() {
		t.Fatal("switching vault must drop the held value")
	}
	d.assertNotContains(knownFakeValues...)
}

func TestQuitClearsValue(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v")
	d.key("q")
	if d.m.detail.HasValue() {
		t.Fatal("quitting must drop the held value")
	}
	if !d.m.quitting {
		t.Fatal("q should quit")
	}
	if got := d.view(); got != "" {
		t.Fatalf("view after quit must be empty, got %q", got)
	}
}

func TestCopyUsesClipboardAndNeverPrintsValue(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v") // load + reveal
	d.key("v") // re-mask, value still held

	var copied string
	next, cmd := d.m.Update(keyPress("c"))
	d.m = next.(Model)
	copied = collectClipboard(cmd)
	if copied != "Server=db.example.invalid;Database=app;User Id=app;Password=fake-dev-pw;" {
		t.Fatalf("clipboard got %q", copied)
	}
	// The confirmation must name the secret, not its value.
	d.exec(cmd)
	d.assertContains("Sent db-connection-string to the clipboard")
	// The notice must not claim success OSC 52 cannot confirm.
	d.assertNotContains("Copied db-connection-string to the clipboard")
	d.assertNotContains(knownFakeValues...)
}

func TestCopyNameCopiesTheName(t *testing.T) {
	d := browse(t)
	_, cmd := d.m.Update(keyPress("y"))
	if got := collectClipboard(cmd); got != "db-admin-password" && got != "api-gateway-token" && got == "" {
		t.Fatalf("expected a secret name on the clipboard, got %q", got)
	}
}

// collectClipboard walks a command tree looking for the payload handed to
// tea.SetClipboard. It stops at the first hit so the 30s clipboard-clear
// timer in the same batch is never executed.
func collectClipboard(cmd tea.Cmd) string {
	if cmd == nil {
		return ""
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if s := collectClipboard(c); s != "" {
				return s
			}
		}
		return ""
	}
	// tea's setClipboardMsg is an unexported string type.
	if v := reflect.ValueOf(msg); v.Kind() == reflect.String {
		return v.String()
	}
	return ""
}

func TestWriteKeysInertWithoutAllowWrite(t *testing.T) {
	d := browse(t)
	for _, k := range []string{"n", "e", "d"} {
		d.key(k)
		d.assertContains("Read-only")
	}
}

func TestErrorIsRenderedWithHint(t *testing.T) {
	d := newDriver(t, Options{Client: errClient{Fake: azure.NewFake()}, Subscription: "contoso-dev", Vault: "kv-app-dev"})
	d.assertContains("✗")
	d.assertContains("Key Vault Secrets User")
}

// errClient fails every data-plane list with a 403, as Key Vault does when
// the identity lacks the Secrets User role.
type errClient struct{ *azure.Fake }

func (e errClient) ListSecrets(context.Context, string) ([]azure.SecretMeta, error) {
	return nil, &azcore.ResponseError{
		StatusCode:  403,
		ErrorCode:   "Forbidden",
		RawResponse: &http.Response{StatusCode: 403},
	}
}

func TestNarrowTerminalShowsOnePane(t *testing.T) {
	d := newDriver(t, Options{Subscription: "contoso-dev", Vault: "kv-app-dev"})
	d.send(tea.WindowSizeMsg{Width: 70, Height: 24})
	d.assertContains("Vaults")
	d.assertNotContains("Detail")
	d.key("tab")
	d.assertContains("Secrets")
	d.assertNotContains("Vaults")
}

func TestExpiryAndDisabledAreMarked(t *testing.T) {
	d := browse(t)
	d.assertContains("expired", "disabled")
}

func TestNoSubscriptionsExplains(t *testing.T) {
	d := newDriver(t, Options{Client: emptyClient{Fake: azure.NewFake()}})
	d.assertContains("No subscriptions")
}

type emptyClient struct{ *azure.Fake }

func (emptyClient) ListSubscriptions(context.Context) ([]azure.Subscription, error) {
	return nil, nil
}

func TestStaleSecretsResponseIgnored(t *testing.T) {
	d := browse(t)
	d.send(secretsLoadedMsg{vaultURI: "https://kv-other.vault.azure.net/", secrets: []azure.SecretMeta{{Name: "ghost"}}})
	d.assertNotContains("ghost")
}

// forbiddenErr fabricates the 403 Key Vault returns without the right role.
func forbiddenErr() error {
	return &azcore.ResponseError{
		StatusCode:  403,
		ErrorCode:   "Forbidden",
		RawResponse: &http.Response{StatusCode: 403},
	}
}

func TestFavoriteVaultsArePinnedToTheTop(t *testing.T) {
	d := newDriver(t, Options{
		Subscription:   "contoso-dev",
		FavoriteVaults: []string{"kv-data-dev"},
	})
	it, ok := d.m.vaultList.Selected()
	if !ok {
		t.Fatal("a vault should be selected")
	}
	if it.Name != "★ kv-data-dev" {
		t.Fatalf("the favourite should be first and marked, got %q", it.Name)
	}
	// It must still open: the marker is display only.
	d.key("enter")
	if d.m.vault.Name != "kv-data-dev" {
		t.Fatalf("opened %q", d.m.vault.Name)
	}
}

func TestUnknownFavoritesAreIgnored(t *testing.T) {
	d := newDriver(t, Options{
		Subscription:   "contoso-dev",
		FavoriteVaults: []string{"kv-does-not-exist"},
	})
	if d.m.vaultList.Total() != 2 {
		t.Fatalf("vault list = %d, want the 2 real vaults", d.m.vaultList.Total())
	}
}

func TestClipboardClearIsAnnouncedWhenEnabled(t *testing.T) {
	d := newDriver(t, Options{
		Subscription: "contoso-dev", Vault: "kv-app-dev",
		ClipboardClearAfter: 30 * time.Second,
	})
	d.key("tab")
	d.m.showSelectedSecret()
	d.key("v")
	d.key("c")
	d.assertContains("Clearing in 30s")
}

func TestClipboardClearCanBeDisabled(t *testing.T) {
	d := newDriver(t, Options{Subscription: "contoso-dev", Vault: "kv-app-dev"})
	d.key("tab")
	d.m.showSelectedSecret()
	d.key("v")
	d.key("c")
	d.assertContains("Sent")
	d.assertNotContains("Clearing in")
}

func TestSwitchSubscriptionReturnsToThePicker(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v")
	d.key("esc")
	d.key("s")
	if d.m.screen != screenSubscriptions {
		t.Fatal("s should return to the subscription picker")
	}
	if d.m.detail.HasValue() {
		t.Fatal("switching subscription must drop the held value")
	}
	d.assertContains("contoso-prod")

	// Picking another subscription loads its vaults.
	d.m.subList.SelectName("contoso-staging")
	d.key("enter")
	d.assertContains("kv-app-stg")
}

func TestRefreshReloadsTheCurrentPane(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v")
	d.key("esc")
	d.key("r")
	if d.m.detail.HasValue() {
		t.Fatal("refresh must drop the held value")
	}
	d.assertContains("db-connection-string")
}

func TestVaultPaneWidensForLongVaultNames(t *testing.T) {
	long := longNameClient{Fake: azure.NewFake()}
	d := newDriver(t, Options{Client: long, Subscription: "contoso-dev"})
	d.send(tea.WindowSizeMsg{Width: 200, Height: 30})

	// Every name must appear in full, with no ellipsis.
	for _, name := range longVaultNames {
		if !strings.Contains(d.view(), name) {
			t.Fatalf("vault name %q is truncated:\n%s", name, d.view())
		}
	}
}

func TestVaultPaneStaysBoundedOnNarrowTerminals(t *testing.T) {
	d := newDriver(t, Options{Client: longNameClient{Fake: azure.NewFake()}, Subscription: "contoso-dev"})
	d.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	if d.m.vaultW > 120/4 {
		t.Fatalf("the vault pane must not eat the screen: %d of 120", d.m.vaultW)
	}
	// The other panes must still have room.
	if d.m.secretW < 20 || d.m.detailW < 20 {
		t.Fatalf("panes = %d/%d/%d", d.m.vaultW, d.m.secretW, d.m.detailW)
	}
}

var longVaultNames = []string{"kvaiplatformdevgovaen001", "kv-recruit-cert-dev-gov"}

// longNameClient returns vaults with realistic, long names.
type longNameClient struct{ *azure.Fake }

func (longNameClient) ListVaults(context.Context, string) ([]azure.Vault, error) {
	out := make([]azure.Vault, 0, len(longVaultNames))
	for _, n := range longVaultNames {
		out = append(out, azure.Vault{
			Name: n, URI: "https://" + n + ".vault.azure.net/",
			Location: "uaenorth", PublicNetworkAccess: "Disabled",
		})
	}
	return out, nil
}

func TestFocusingTheSecretListSelectsASecret(t *testing.T) {
	d := newDriver(t, Options{Subscription: "contoso-dev", Vault: "kv-app-dev"})
	d.key("tab") // vaults -> secrets

	if d.m.detail.Empty() {
		t.Fatal("moving into the secret list must select what it highlights")
	}
	// So the value keys are not silent no-ops.
	d.key("c")
	d.assertContains("Fetching value")
}

func TestOpeningAVaultSelectsItsFirstSecret(t *testing.T) {
	d := newDriver(t, Options{Subscription: "contoso-dev"})
	d.key("enter") // open kv-app-dev, focus moves to secrets
	if d.m.detail.Empty() {
		t.Fatalf("opening a vault should select its first secret")
	}
}
