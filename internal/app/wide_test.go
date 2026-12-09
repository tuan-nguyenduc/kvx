package app

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

func TestWideValueViewShowsTheValueUnwrapped(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("V") // load and show full width

	if d.m.mode != modeValue {
		t.Fatalf("V should open the full-width value view, mode = %v", d.m.mode)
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

func TestWideValueViewFetchesThenOpens(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("V") // one press: fetch, then show
	if !d.m.detail.HasValue() {
		t.Fatal("V should have fetched the value")
	}
	if d.m.mode != modeValue {
		t.Fatal("V should open the view once the value arrives")
	}
}

func TestWideValueViewNeedsASecret(t *testing.T) {
	d := newDriver(t, Options{Subscription: "contoso-dev", Vault: "kv-app-dev"})
	d.key("V") // focus on vaults, nothing selected
	if d.m.mode == modeValue {
		t.Fatal("V needs a selected secret")
	}
}

// shortValueClient holds a value that fits the detail pane on one line.
type shortValueClient struct{ *azure.Fake }

func (shortValueClient) GetSecret(_ context.Context, _, name, _ string) (azure.SecretValue, error) {
	return azure.SecretValue{
		SecretMeta: azure.SecretMeta{Name: name, Version: "v1", Enabled: true},
		Value:      "short-pw",
	}, nil
}

func TestShortValueRevealsInThePane(t *testing.T) {
	d := newDriver(t, Options{
		Client: shortValueClient{azure.NewFake()}, Subscription: "contoso-dev", Vault: "kv-app-dev",
	})
	d.key("tab")
	d.m.showSelectedSecret()
	d.key("v")

	if d.m.mode != modeBrowse {
		t.Fatal("a value that fits should reveal in place, not take over the screen")
	}
	d.assertContains("short-pw", "Vaults", "Secrets") // panes still visible
}

// TestLongValueIsNeverShownWrapped is the point of the whole wide view: a
// value split over two lines cannot be copied by selecting it.
func TestLongValueIsNeverShownWrapped(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v")

	const want = "Server=db.example.invalid;Database=app;User Id=app;Password=fake-dev-pw;"
	view := d.view()
	if !strings.Contains(view, want) {
		t.Fatalf("the value must appear whole on one line:\n%s", view)
	}
	if d.m.mode != modeValue {
		t.Fatal("a value too long for the pane should reveal full width")
	}
}

func TestRevealTogglesBackToMasked(t *testing.T) {
	d := newDriver(t, Options{
		Client: shortValueClient{azure.NewFake()}, Subscription: "contoso-dev", Vault: "kv-app-dev",
	})
	d.key("tab")
	d.m.showSelectedSecret()
	d.key("v")
	d.key("v")
	if d.m.detail.Revealed() {
		t.Fatal("a second v should re-mask")
	}
	d.assertNotContains("short-pw")
}

func TestCopyDoesNotPutTheValueOnScreen(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("c") // fetches, but must not display

	if !d.m.detail.HasValue() {
		t.Fatal("c should fetch the value")
	}
	if d.m.detail.Revealed() || d.m.mode == modeValue {
		t.Fatal("copying must not reveal the value")
	}
	d.assertNotContains(knownFakeValues...)
}

func TestWideViewMentionsPrintOnlyWhenTheValueStillWraps(t *testing.T) {
	// A value that fits the terminal needs no p: the hint must not mention it.
	d := browse(t)
	d.key("tab")
	d.key("v") // 72 chars, terminal is 120 wide
	if d.m.mode != modeValue {
		t.Fatal("expected the full-width view")
	}
	if strings.Contains(d.view(), "p prints") {
		t.Fatalf("p should stay out of the way when it is not needed:\n%s", d.view())
	}

	// Now a value wider than the terminal.
	d.send(tea.WindowSizeMsg{Width: 40, Height: 24})
	if !strings.Contains(d.view(), "p prints") {
		t.Fatalf("p should be offered when the value cannot fit:\n%s", d.view())
	}
}
