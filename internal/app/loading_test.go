package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// slowDriver builds a model without running Init's commands to completion, so
// a test can look at the screen while the first call is still in flight.
func pendingDriver(t *testing.T) *driver {
	t.Helper()
	d := &driver{t: t, m: New(Options{
		Client:     azure.NewFake(),
		Classifier: &azure.Classifier{Resolver: privateResolver{}},
	})}
	d.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	return d
}

func TestStartupShowsLoadingNotABlankBox(t *testing.T) {
	d := pendingDriver(t)
	view := d.view()
	if !strings.Contains(view, "loading subscriptions") {
		t.Fatalf("startup should say it is loading:\n%s", view)
	}
}

func TestInFlightCountReturnsToZero(t *testing.T) {
	d := newDriver(t, Options{}) // runs Init and settles
	if d.m.loading != 0 {
		t.Fatalf("after the first load settles, loading = %d, want 0", d.m.loading)
	}

	d.m.subList.SelectName("contoso-dev")
	d.key("enter")
	if d.m.loading != 0 {
		t.Fatalf("after vaults load, loading = %d, want 0", d.m.loading)
	}

	d.key("tab") // open a vault, loading secrets
	if d.m.loading != 0 {
		t.Fatalf("after secrets load, loading = %d, want 0", d.m.loading)
	}
}

func TestVaultPaneShowsLoadingWhileEmpty(t *testing.T) {
	d := pendingDriver(t)
	d.m.screen = screenMain
	d.m.sub = azure.Subscription{Name: "contoso-dev"}
	if !strings.Contains(d.view(), "loading") {
		t.Fatalf("an empty vault pane mid-load should say so:\n%s", d.view())
	}
}

func TestLoadedPanesDropTheSpinner(t *testing.T) {
	d := browse(t)
	if strings.Contains(d.view(), "loading") {
		t.Fatalf("nothing is in flight; the spinner should be gone:\n%s", d.view())
	}
}
