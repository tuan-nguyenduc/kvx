package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/tuan-nguyenduc/kvx/internal/azure"
)

// hostileVault serves a secret whose value is a terminal command. Anyone who
// can write to a shared vault can plant one.
type hostileVault struct{ *azure.Fake }

// setClipboard is OSC 52: displayed raw, it would overwrite the reader's
// clipboard with the attacker's payload.
const setClipboard = "\x1b]52;c;aGlqYWNrZWQ=\x07"

func (hostileVault) ListSecrets(context.Context, string) ([]azure.SecretMeta, error) {
	return []azure.SecretMeta{{
		Name: "innocent-looking", Version: "v1", Enabled: true,
		ContentType: "text/plain" + setClipboard,
		Tags:        map[string]string{"owner": "team" + setClipboard},
	}}, nil
}

func (hostileVault) GetSecret(_ context.Context, _, name, _ string) (azure.SecretValue, error) {
	return azure.SecretValue{
		SecretMeta: azure.SecretMeta{Name: name, Version: "v1", Enabled: true},
		Value:      setClipboard + "looks-ordinary",
	}, nil
}

func hostile(t *testing.T) *driver {
	t.Helper()
	return newDriver(t, Options{
		Client: hostileVault{azure.NewFake()}, Subscription: "contoso-dev", Vault: "kv-app-dev",
	})
}

// assertNoRawEscapes checks the rendered screen for control characters that
// came from vault data. Styling adds its own escapes, so look for the OSC 52
// introducer specifically.
func assertNoRawEscapes(t *testing.T, view string) {
	t.Helper()
	if strings.Contains(view, "\x1b]52") {
		t.Fatalf("an OSC 52 sequence from vault data reached the terminal:\n%q", view)
	}
	if strings.ContainsRune(view, 0x07) {
		t.Fatalf("a BEL from vault data reached the terminal")
	}
}

func TestHostileValueCannotDriveTheTerminal(t *testing.T) {
	d := hostile(t)
	d.key("tab")
	d.key("v") // load and reveal

	view := d.m.View().Content
	assertNoRawEscapes(t, view)
	if !strings.Contains(stripANSI(view), `\x1b`) {
		t.Fatalf("the escape should be visible as text:\n%s", stripANSI(view))
	}
	if !strings.Contains(stripANSI(view), "control characters") {
		t.Fatalf("the user should be told the value is not what it looks like:\n%s", stripANSI(view))
	}
}

func TestHostileMetadataCannotDriveTheTerminal(t *testing.T) {
	d := hostile(t)
	d.key("tab")
	assertNoRawEscapes(t, d.m.View().Content)
}

func TestHostileValueIsEscapedInTheRawDump(t *testing.T) {
	var out bytes.Buffer
	r := &rawValue{name: "innocent-looking", value: setClipboard + "looks-ordinary"}
	r.SetStdout(&out)
	r.SetStdin(strings.NewReader("\n"))
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	assertNoRawEscapes(t, out.String())
	if !strings.Contains(out.String(), "control characters") {
		t.Fatal("the dump should warn that what is shown is escaped")
	}
}

// TestClipboardStillGetsTheRealValue: the clipboard carries base64, so an
// escape cannot break out of it, and sanitising there would corrupt the
// secret the user asked for.
func TestClipboardStillGetsTheRealValue(t *testing.T) {
	d := hostile(t)
	d.key("tab")
	d.key("c") // fetch
	_, cmd := d.m.Update(keyPress("c"))

	got := collectClipboard(cmd)
	if got != setClipboard+"looks-ordinary" {
		t.Fatalf("the clipboard must carry the stored value, got %q", got)
	}
}

func TestWideViewWarnsAboutControlCharacters(t *testing.T) {
	d := hostile(t)
	d.key("tab")
	d.key("V") // full-width view

	view := stripANSI(d.m.View().Content)
	if !strings.Contains(view, "Contains control characters") {
		t.Fatalf("the view must say what it is showing is escaped:\n%s", view)
	}
	assertNoRawEscapes(t, d.m.View().Content)
}
