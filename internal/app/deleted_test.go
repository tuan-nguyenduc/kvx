package app

import (
	"context"
	"strings"
	"testing"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// recordingRecover notes recovery calls so tests can prove none happened.
type recordingRecover struct {
	*azure.Fake
	recovered []string
}

func (r *recordingRecover) RecoverDeletedSecret(ctx context.Context, uri, name string) error {
	r.recovered = append(r.recovered, name)
	return r.Fake.RecoverDeletedSecret(ctx, uri, name)
}

func deletedView(t *testing.T, allowWrite bool) (*driver, *recordingRecover) {
	t.Helper()
	rec := &recordingRecover{Fake: azure.NewFake()}
	d := newDriver(t, Options{
		Client: rec, Subscription: "contoso-dev", Vault: "kv-app-dev", AllowWrite: allowWrite,
	})
	d.key("D")
	return d, rec
}

func TestDeletedListsRecoverableSecrets(t *testing.T) {
	d, _ := deletedView(t, false)
	if d.m.mode != modeDeleted {
		t.Fatalf("D should open the deleted list, mode = %v", d.m.mode)
	}
	d.assertContains("old-api-key", "Recoverable in kv-app-dev")
	// The purge deadline is the useful fact: it says how long you have.
	if !strings.Contains(d.view(), "purged in") {
		t.Fatalf("the purge deadline should be shown:\n%s", d.view())
	}
}

func TestDeletedShowsNoValues(t *testing.T) {
	d, _ := deletedView(t, false)
	for _, v := range allFakeValues(t) {
		if v != "" && strings.Contains(d.view(), v) {
			t.Fatalf("the deleted list leaked a value: %q", v)
		}
	}
}

func TestRecoverNeedsAllowWrite(t *testing.T) {
	d, rec := deletedView(t, false)
	d.key("enter")
	d.assertContains("Read-only")
	if len(rec.recovered) != 0 {
		t.Fatalf("recovery happened without --allow-write: %v", rec.recovered)
	}
}

func TestRecoverRequiresConfirmation(t *testing.T) {
	d, rec := deletedView(t, true)
	d.key("enter")
	d.assertContains("Recover secret?", "old-api-key", "kv-app-dev")
	if len(rec.recovered) != 0 {
		t.Fatal("the recovery must not happen before confirmation")
	}

	d.key("n") // refuse
	if len(rec.recovered) != 0 {
		t.Fatalf("n recovered anyway: %v", rec.recovered)
	}

	d.key("D")
	d.key("enter")
	d.key("y")
	if len(rec.recovered) != 1 || rec.recovered[0] != "old-api-key" {
		t.Fatalf("recovered = %v", rec.recovered)
	}
	d.assertContains("Recovered old-api-key")
	// It should be back in the live list after the refresh.
	d.assertContains("old-api-key")
}

func TestDeletedEmptySaysSo(t *testing.T) {
	// kv-data-dev has nothing deleted.
	d := newDriver(t, Options{Subscription: "contoso-dev", Vault: "kv-data-dev"})
	d.key("D")
	if d.m.mode == modeDeleted {
		t.Fatal("an empty deleted list should not open a view")
	}
	d.assertContains("Nothing is recoverable")
}

func TestDeletedNeedsAVault(t *testing.T) {
	d := newDriver(t, Options{Subscription: "contoso-dev"})
	d.m.vault = azure.Vault{}
	d.key("D")
	d.assertContains("Pick a vault first")
}

func TestDeletedEscapeReturns(t *testing.T) {
	d, _ := deletedView(t, false)
	d.key("esc")
	if d.m.mode != modeBrowse {
		t.Fatal("esc should close the deleted list")
	}
}
