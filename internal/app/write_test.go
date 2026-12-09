package app

import (
	"context"
	"strings"
	"testing"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// recordingClient notes every write so tests can prove none happened.
type recordingClient struct {
	*azure.Fake
	sets    []string // "name=value"
	updates []string // "name:enabled"
}

func (r *recordingClient) SetSecret(ctx context.Context, uri, name, value string, o azure.SetOptions) (azure.SecretMeta, error) {
	r.sets = append(r.sets, name+"="+value)
	return r.Fake.SetSecret(ctx, uri, name, value, o)
}

func (r *recordingClient) UpdateSecretProperties(ctx context.Context, uri, name, version string, p azure.PropsUpdate) error {
	state := "nil"
	if p.Enabled != nil {
		state = map[bool]string{true: "enabled", false: "disabled"}[*p.Enabled]
	}
	r.updates = append(r.updates, name+":"+state)
	return r.Fake.UpdateSecretProperties(ctx, uri, name, version, p)
}

// writable opens a vault with writes enabled and a recording client.
func writable(t *testing.T) (*driver, *recordingClient) {
	t.Helper()
	rec := &recordingClient{Fake: azure.NewFake()}
	d := newDriver(t, Options{
		Client: rec, Subscription: "contoso-dev", Vault: "kv-app-dev", AllowWrite: true,
	})
	d.key("tab")
	if !d.m.secretList.SelectName("db-admin-password") {
		t.Fatal("expected db-admin-password in the list")
	}
	d.m.showSelectedSecret()
	return d, rec
}

func (d *driver) typeText(s string) {
	for _, r := range s {
		d.key(string(r))
	}
}

func TestWriteKeysDoNothingWithoutAllowWrite(t *testing.T) {
	rec := &recordingClient{Fake: azure.NewFake()}
	d := newDriver(t, Options{Client: rec, Subscription: "contoso-dev", Vault: "kv-app-dev"})
	d.key("tab")

	for _, k := range []string{"n", "e", "d"} {
		d.key(k)
		d.assertContains("Read-only")
		if d.m.mode != modeBrowse {
			t.Fatalf("%q opened a dialog without --allow-write", k)
		}
	}
	if len(rec.sets) != 0 || len(rec.updates) != 0 {
		t.Fatalf("writes happened without --allow-write: %v %v", rec.sets, rec.updates)
	}
}

func TestEditRequiresConfirmation(t *testing.T) {
	d, rec := writable(t)

	d.key("e")
	if d.m.mode != modeDialog {
		t.Fatal("e should open the value prompt")
	}
	d.typeText("new-pw")
	d.assertNotContains("new-pw") // the prompt is masked
	d.key("enter")

	// Now at the confirmation, which must name the vault and the secret.
	d.assertContains("Write to Key Vault?", "db-admin-password", "kv-app-dev")
	d.assertNotContains("new-pw")
	if len(rec.sets) != 0 {
		t.Fatal("the write must not happen before confirmation")
	}

	d.key("y")
	if len(rec.sets) != 1 || rec.sets[0] != "db-admin-password=new-pw" {
		t.Fatalf("writes = %v", rec.sets)
	}
	d.assertContains("Saved a new version of db-admin-password")
	d.assertNotContains("new-pw")
}

func TestEnterAloneDoesNotConfirmAWrite(t *testing.T) {
	d, rec := writable(t)
	d.key("e")
	d.typeText("x")
	d.key("enter") // to the confirmation
	d.key("enter") // a reflexive second enter must not write
	if len(rec.sets) != 0 {
		t.Fatalf("enter confirmed a write: %v", rec.sets)
	}
	if d.m.mode != modeBrowse {
		t.Fatal("enter on a confirmation should cancel the flow")
	}
	d.assertContains("Cancelled")
}

func TestEscapeCancelsAndWipesTheValue(t *testing.T) {
	d, rec := writable(t)
	d.key("e")
	d.typeText("secret-to-discard")
	d.key("esc")

	if len(rec.sets) != 0 {
		t.Fatalf("esc wrote something: %v", rec.sets)
	}
	if d.m.flow != nil {
		t.Fatal("the flow must be dropped on cancel")
	}
	d.assertContains("Cancelled")
	d.assertNotContains("secret-to-discard")
}

func TestNewSecretAsksNameThenValueThenConfirm(t *testing.T) {
	d, rec := writable(t)

	d.key("n")
	d.assertContains("New secret")
	d.typeText("brand-new-secret")
	d.key("enter")

	d.assertContains("New value", "brand-new-secret")
	d.typeText("its-value")
	d.assertNotContains("its-value")
	d.key("enter")

	d.assertContains("Write to Key Vault?", "brand-new-secret", "kv-app-dev")
	if len(rec.sets) != 0 {
		t.Fatal("not yet")
	}
	d.key("y")

	if len(rec.sets) != 1 || rec.sets[0] != "brand-new-secret=its-value" {
		t.Fatalf("writes = %v", rec.sets)
	}
	// The new secret must appear in the refreshed list.
	d.assertContains("brand-new-secret")
}

func TestNewSecretRejectsAnEmptyName(t *testing.T) {
	d, rec := writable(t)
	d.key("n")
	d.key("enter")
	d.assertContains("needs a name")
	if len(rec.sets) != 0 {
		t.Fatal("nothing should be written")
	}
}

func TestToggleEnabledConfirmsFirst(t *testing.T) {
	d, rec := writable(t)

	d.key("d")
	d.assertContains("Disable secret?", "db-admin-password", "kv-app-dev")
	if len(rec.updates) != 0 {
		t.Fatal("the toggle must not happen before confirmation")
	}

	d.key("n") // refuse
	if len(rec.updates) != 0 {
		t.Fatalf("n performed the write: %v", rec.updates)
	}
	d.assertContains("Cancelled")

	d.key("d")
	d.key("y")
	if len(rec.updates) != 1 || rec.updates[0] != "db-admin-password:disabled" {
		t.Fatalf("updates = %v", rec.updates)
	}
}

func TestQuitKeyIsInertInsideADialog(t *testing.T) {
	d, _ := writable(t)
	d.key("n")
	d.typeText("q")
	if d.m.quitting {
		t.Fatal("q must type, not quit, while a dialog is open")
	}
	if d.m.mode != modeDialog {
		t.Fatal("the dialog should still be open")
	}
}

func TestWriteErrorsAreClassified(t *testing.T) {
	d := newDriver(t, Options{Client: failingWriter{azure.NewFake()}, Subscription: "contoso-dev", Vault: "kv-app-dev", AllowWrite: true})
	d.key("tab")
	d.m.showSelectedSecret()
	d.key("e")
	d.typeText("v")
	d.key("enter")
	d.key("y")
	d.assertContains("✗")
	if !strings.Contains(d.view(), "permission") && !strings.Contains(d.view(), "Secrets Officer") {
		t.Fatalf("a 403 on write should explain the role:\n%s", d.view())
	}
}

type failingWriter struct{ *azure.Fake }

func (failingWriter) SetSecret(context.Context, string, string, string, azure.SetOptions) (azure.SecretMeta, error) {
	return azure.SecretMeta{}, forbiddenErr()
}
