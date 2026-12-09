package app

import (
	"strings"
	"testing"
)

// openHistory selects db-connection-string (the fake's multi-version secret)
// and opens its history.
func openHistory(t *testing.T) *driver {
	t.Helper()
	d := browse(t)
	d.key("tab")
	d.key("H")
	if d.m.mode != modeHistory {
		t.Fatalf("H should open the history, mode = %v", d.m.mode)
	}
	return d
}

func TestHistoryListsEveryVersionNewestFirst(t *testing.T) {
	d := openHistory(t)
	d.assertContains("History of db-connection-string")
	if d.m.versionList.Total() < 3 {
		t.Fatalf("expected several versions, got %d", d.m.versionList.Total())
	}
	d.assertContains("current")

	first := d.m.versions[0]
	last := d.m.versions[len(d.m.versions)-1]
	if first.Updated.Before(*last.Updated) {
		t.Fatal("history must be newest first")
	}
}

func TestHistoryShowsNoValues(t *testing.T) {
	d := openHistory(t)
	for _, value := range allFakeValues(t) {
		if value != "" && strings.Contains(d.view(), value) {
			t.Fatalf("history leaked a value: %q", value)
		}
	}
}

func TestHistoryEscapeReturnsToBrowsing(t *testing.T) {
	d := openHistory(t)
	d.key("esc")
	if d.m.mode != modeBrowse {
		t.Fatal("esc should close the history")
	}
	d.assertContains("Detail")
}

func TestHistoryToggleWithH(t *testing.T) {
	d := openHistory(t)
	d.key("H")
	if d.m.mode != modeBrowse {
		t.Fatal("H should close the history again")
	}
}

func TestSelectingAnOlderVersionShowsThatValue(t *testing.T) {
	d := openHistory(t)
	d.key("down")
	d.key("down") // the oldest of the three
	it, ok := d.m.versionList.Selected()
	if !ok {
		t.Fatal("a version should be selected")
	}
	want, found := d.m.versionByRow(it.Name)
	if !found {
		t.Fatalf("row %q has no metadata", it.Name)
	}

	d.key("enter")
	if d.m.mode != modeBrowse && d.m.mode != modeValue {
		t.Fatalf("enter should show the version, mode = %v", d.m.mode)
	}
	if got := d.m.detail.Meta().Version; got != want.Version {
		t.Fatalf("detail shows version %q, want %q", got, want.Version)
	}
	// enter fetches the value for that version, revealed by the fetch path.
	d.assertContains("fake-old-1")
	d.assertNotContains("fake-dev-pw")
}

func TestHistoryNeedsASecret(t *testing.T) {
	d := newDriver(t, Options{Subscription: "contoso-dev", Vault: "kv-app-dev"})
	d.key("H") // focus is on the vault pane; no secret selected
	if d.m.mode == modeHistory {
		t.Fatal("history needs a selected secret")
	}
	d.assertContains("Pick a secret first")
}
