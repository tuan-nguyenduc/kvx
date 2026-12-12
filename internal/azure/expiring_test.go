package azure

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestFindExpiring(t *testing.T) {
	ctx := context.Background()
	f := NewFake()
	subs, _ := f.ListSubscriptions(ctx)

	rep, err := FindExpiring(ctx, f, subs, 30*24*time.Hour, testClassifier())
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Items) == 0 {
		t.Fatal("the fake has secrets expiring inside 30 days")
	}

	// Soonest first, and the already-expired one leads.
	for i := 1; i < len(rep.Items); i++ {
		if rep.Items[i-1].Secret.Expires.After(*rep.Items[i].Secret.Expires) {
			t.Fatal("results must be sorted soonest first")
		}
	}
	if !rep.Items[0].Expired() {
		t.Fatalf("the expired secret should lead, got %q", rep.Items[0].Secret.Name)
	}

	// Every item must name where it lives.
	for _, it := range rep.Items {
		if it.Vault == "" || it.Subscription == "" {
			t.Fatalf("item missing location: %+v", it)
		}
		if it.Secret.Expires == nil {
			t.Fatal("items without an expiry date must be skipped")
		}
	}
	if rep.Scanned < 4 {
		t.Fatalf("scanned = %d, want every vault", rep.Scanned)
	}
}

func TestFindExpiringWindowIsRespected(t *testing.T) {
	ctx := context.Background()
	f := NewFake()
	subs, _ := f.ListSubscriptions(ctx)

	narrow, err := FindExpiring(ctx, f, subs, 24*time.Hour, testClassifier())
	if err != nil {
		t.Fatal(err)
	}
	wide, _ := FindExpiring(ctx, f, subs, 365*24*time.Hour, testClassifier())
	if len(narrow.Items) >= len(wide.Items) {
		t.Fatalf("a narrower window must match fewer: %d vs %d", len(narrow.Items), len(wide.Items))
	}
	// A one-day window still includes anything already expired.
	for _, it := range narrow.Items {
		if !it.Expired() && it.Secret.Expires.After(time.Now().Add(24*time.Hour)) {
			t.Fatalf("%q is outside the window", it.Secret.Name)
		}
	}
}

func TestFindExpiringRecordsUnreadableVaults(t *testing.T) {
	ctx := context.Background()
	c := partlyForbidden{Fake: NewFake()}
	subs, _ := c.ListSubscriptions(ctx)

	rep, err := FindExpiring(ctx, c, subs, 30*24*time.Hour, testClassifier())
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Unreadable) == 0 {
		t.Fatal("a vault that refuses must be reported, not silently dropped")
	}
	found := false
	for _, u := range rep.Unreadable {
		if u.Vault == "kv-app-dev" {
			found = true
			if u.Reason == "" {
				t.Fatal("an unreadable vault must come with a reason, not just a name")
			}
		}
	}
	if !found {
		t.Fatalf("unreadable = %+v", rep.Unreadable)
	}
}

type partlyForbidden struct{ *Fake }

func (p partlyForbidden) ListSecrets(ctx context.Context, uri string) ([]SecretMeta, error) {
	if strings.Contains(uri, "kv-app-dev") {
		return nil, ErrForbidden
	}
	return p.Fake.ListSecrets(ctx, uri)
}

// testClassifier resolves every host to a private address so classification
// never depends on the machine running the tests.
func testClassifier() *Classifier {
	return &Classifier{Resolver: stubResolver{addrs: ips("10.0.0.4")}}
}

// TestFindExpiringDistinguishesWhyAVaultFailed proves the report says what
// actually happened rather than always blaming RBAC.
func TestFindExpiringDistinguishesWhyAVaultFailed(t *testing.T) {
	ctx := context.Background()
	c := unreachableVault{Fake: NewFake()}
	subs, _ := c.ListSubscriptions(ctx)

	rep, err := FindExpiring(ctx, c, subs, 30*24*time.Hour, testClassifier())
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range rep.Unreadable {
		if u.Vault != "kv-app-dev" {
			continue
		}
		if strings.Contains(u.Reason+u.Hint, "Key Vault Secrets User") {
			t.Fatalf("a network failure must not be reported as a missing role: %+v", u)
		}
		return
	}
	t.Fatal("kv-app-dev should be reported as unreadable")
}

// unreachableVault fails with a timeout, as a vault whose private endpoint is
// not linked to this VNet does.
type unreachableVault struct{ *Fake }

func (u unreachableVault) ListSecrets(ctx context.Context, uri string) ([]SecretMeta, error) {
	if strings.Contains(uri, "kv-app-dev") {
		return nil, context.DeadlineExceeded
	}
	return u.Fake.ListSecrets(ctx, uri)
}
