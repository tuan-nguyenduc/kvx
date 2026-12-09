package app

import (
	"os"
	"testing"
)

// TestRenderDemo prints the demo screen when KVX_SHOW=1, so a human can eyeball
// the layout without a terminal. It asserts nothing beyond the view rendering.
func TestRenderDemo(t *testing.T) {
	if os.Getenv("KVX_SHOW") == "" {
		t.Skip("set KVX_SHOW=1 to print the demo screen")
	}
	d := browse(t)
	d.key("tab")
	d.key("v")
	t.Log("\n" + d.m.View().Content)
}

func TestRenderSearch(t *testing.T) {
	if os.Getenv("KVX_SHOW") == "" {
		t.Skip("set KVX_SHOW=1 to print the search screen")
	}
	d := newDriver(t, Options{Subscription: "contoso-dev"})
	d.key("F")
	for _, r := range "key" {
		d.key(string(r))
	}
	t.Log("\n" + d.m.View().Content)
}
