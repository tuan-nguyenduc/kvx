package app

import (
	"bytes"
	"strings"
	"testing"
)

// TestDebugLogNeverContainsSecretValues drives a full browse-reveal-copy flow
// with --debug on and asserts that no value the fake holds appears in the
// log. This is the guard for the first rule in SECURITY.md.
func TestDebugLogNeverContainsSecretValues(t *testing.T) {
	var log bytes.Buffer
	d := newDriver(t, Options{
		Subscription: "contoso-dev",
		Vault:        "kv-app-dev",
		Log:          &log,
	})

	// Browse every vault and reveal and copy every secret we can reach.
	d.key("tab")
	for i := 0; i < 10; i++ {
		d.key("v") // fetch + reveal
		d.key("V") // full-width value view
		d.key("esc")
		d.key("c") // copy
		d.key("y") // copy name
		d.key("down")
	}
	d.key("/")
	for _, r := range "pass" {
		d.key(string(r))
	}
	d.key("esc")
	d.key("r") // refresh
	d.key("H") // history
	d.key("q")

	out := log.String()
	if out == "" {
		t.Fatal("--debug produced no log at all")
	}
	for _, value := range allFakeValues(t) {
		if value == "" {
			continue
		}
		if strings.Contains(out, value) {
			t.Fatalf("debug log leaked a secret value (%q)\n--- log ---\n%s", value, out)
		}
	}
	// A useful log still names what happened.
	if !strings.Contains(out, "secretValueMsg") || !strings.Contains(out, "redacted") {
		t.Fatalf("debug log should record the fetch and say it was redacted:\n%s", out)
	}
}

func TestViewNeverContainsUnrevealedValues(t *testing.T) {
	d := browse(t)
	d.key("tab")
	// Walk the whole list without pressing v: nothing may be shown.
	for i := 0; i < 10; i++ {
		d.key("down")
		for _, value := range allFakeValues(t) {
			if value != "" && strings.Contains(d.view(), value) {
				t.Fatalf("value %q shown without a reveal", value)
			}
		}
	}
}
