package app

import (
	"strings"
	"testing"
)

func TestWideValueViewShowsTheValueUnwrapped(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v") // load and reveal
	d.key("V")

	if d.m.mode != modeValue {
		t.Fatal("V should open the full-width value view")
	}
	view := d.view()
	const want = "Server=db.example.invalid;Database=app;User Id=app;Password=fake-dev-pw;"
	if !strings.Contains(view, want) {
		t.Fatalf("the whole value must appear on one line:\n%s", view)
	}
	// It must name the secret and vault so you know what you are copying.
	if !strings.Contains(view, "db-connection-string") || !strings.Contains(view, "kv-app-dev") {
		t.Fatalf("missing context:\n%s", view)
	}
}

func TestWideValueViewExitsAndRemasks(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v")
	d.key("V")
	d.key("esc")

	if d.m.mode != modeBrowse {
		t.Fatal("any key should leave the value view")
	}
	if d.m.detail.Revealed() {
		t.Fatal("leaving the value view must re-mask")
	}
	d.assertNotContains(knownFakeValues...)
}

func TestWideValueViewFetchesWhenNoValueLoaded(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("V") // no v first
	if d.m.mode == modeValue {
		t.Fatal("V must not show a view before the value is loaded")
	}
	d.assertContains("press V again")
	if !d.m.detail.HasValue() {
		t.Fatal("V should have fetched the value")
	}

	d.key("V")
	if d.m.mode != modeValue {
		t.Fatal("the second V should open the view")
	}
}

func TestWideValueViewNeedsASecret(t *testing.T) {
	d := newDriver(t, Options{Subscription: "contoso-dev", Vault: "kv-app-dev"})
	d.key("V") // focus on vaults, nothing selected
	if d.m.mode == modeValue {
		t.Fatal("V needs a selected secret")
	}
}
