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

// recordingDelete notes delete calls so tests can prove none happened.
type recordingDelete struct {
	*azure.Fake
	deletedNames []string
}

func (r *recordingDelete) DeleteSecret(ctx context.Context, uri, name string) error {
	r.deletedNames = append(r.deletedNames, name)
	return r.Fake.DeleteSecret(ctx, uri, name)
}

func deletable(t *testing.T, allowWrite bool) (*driver, *recordingDelete) {
	t.Helper()
	rec := &recordingDelete{Fake: azure.NewFake()}
	d := newDriver(t, Options{
		Client: rec, Subscription: "contoso-dev", Vault: "kv-app-dev", AllowWrite: allowWrite,
	})
	d.key("tab")
	if !d.m.secretList.SelectName("redis-primary-key") {
		t.Fatal("expected redis-primary-key")
	}
	d.m.showSelectedSecret()
	return d, rec
}

func TestDeleteNeedsAllowWrite(t *testing.T) {
	d, rec := deletable(t, false)
	d.key("x")
	d.assertContains("Read-only")
	if len(rec.deletedNames) != 0 {
		t.Fatalf("a delete happened without --allow-write: %v", rec.deletedNames)
	}
}

func TestDeleteRequiresConfirmationAndSaysItIsRecoverable(t *testing.T) {
	d, rec := deletable(t, true)
	d.key("x")

	d.assertContains("Delete secret?", "redis-primary-key", "kv-app-dev")
	// The dialog must say what kind of delete this is.
	view := d.view()
	if !strings.Contains(view, "recoverable") || !strings.Contains(view, "does not purge") {
		t.Fatalf("the confirmation must say this is a soft delete:\n%s", view)
	}
	if len(rec.deletedNames) != 0 {
		t.Fatal("nothing should be deleted before confirmation")
	}

	d.key("n")
	if len(rec.deletedNames) != 0 {
		t.Fatalf("n deleted anyway: %v", rec.deletedNames)
	}

	d.key("x")
	d.key("y")
	if len(rec.deletedNames) != 1 || rec.deletedNames[0] != "redis-primary-key" {
		t.Fatalf("deleted = %v", rec.deletedNames)
	}
	d.assertContains("press D to recover it")
}

func TestDeletedSecretLeavesTheListAndAppearsUnderD(t *testing.T) {
	d, _ := deletable(t, true)
	d.key("x")
	d.key("y")

	// Gone from the live list...
	for _, it := range d.m.secretList.Items() {
		if it.Name == "redis-primary-key" {
			t.Fatal("a deleted secret must leave the live list")
		}
	}

	// ...and recoverable under D.
	d.key("D")
	d.assertContains("redis-primary-key", "Recoverable in kv-app-dev")
}

// TestRecreatingADeletedNameExplainsItself is the 409 Key Vault returns when
// a deleted name is reused before it is purged.
func TestRecreatingADeletedNameExplainsItself(t *testing.T) {
	d, _ := deletable(t, true)
	d.key("x")
	d.key("y") // redis-primary-key is now soft-deleted

	d.key("n")
	d.typeText("redis-primary-key")
	d.key("enter")
	d.typeText("some-value")
	d.key("enter")
	d.key("y")

	view := d.view()
	if !strings.Contains(view, "deleted but still recoverable") {
		t.Fatalf("a 409 must explain the name is taken by a deleted secret:\n%s", view)
	}
	if !strings.Contains(view, "Press D to recover") {
		t.Fatalf("it should say what to do about it:\n%s", view)
	}
}
