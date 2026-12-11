package ui

import (
	"strings"
	"testing"
)

func TestSanitizeNeutralisesTerminalEscapes(t *testing.T) {
	// The attack: a secret whose value sets the reader's clipboard.
	const attack = "\x1b]52;c;ZXZpbA==\x07harmless-looking"

	got := Sanitize(attack)
	if strings.ContainsRune(got, 0x1b) {
		t.Fatalf("an escape character survived sanitising: %q", got)
	}
	if strings.ContainsRune(got, 0x07) {
		t.Fatalf("a BEL survived sanitising: %q", got)
	}
	if !strings.Contains(got, `\x1b`) {
		t.Fatalf("the escape should still be visible as text: %q", got)
	}
	if !strings.Contains(got, "harmless-looking") {
		t.Fatalf("printable text must survive: %q", got)
	}
}

func TestSanitizeLeavesOrdinaryValuesAlone(t *testing.T) {
	for _, s := range []string{
		"fake-password-01",
		"postgresql://user:pw@host:5432/db?sslmode=require",
		"mật-khẩu-tiếng-việt",
		"emoji 🔑 ok",
		"",
	} {
		if got := Sanitize(s); got != s {
			t.Errorf("Sanitize(%q) = %q, want it unchanged", s, got)
		}
		if HasControl(s) {
			t.Errorf("HasControl(%q) should be false", s)
		}
	}
}

func TestSanitizeCommonWhitespace(t *testing.T) {
	got := Sanitize("line1\nline2\ttab\rcr")
	for _, want := range []string{`\n`, `\t`, `\r`} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing from %q", want, got)
		}
	}
	if strings.ContainsAny(got, "\n\t\r") {
		t.Fatalf("raw whitespace control characters survived: %q", got)
	}
}

func TestHasControl(t *testing.T) {
	for _, s := range []string{"\x1b[31m", "a\x00b", "line\n", "\x07", "\x7f"} {
		if !HasControl(s) {
			t.Errorf("HasControl(%q) should be true", s)
		}
	}
}

func TestSanitizeIsIdempotent(t *testing.T) {
	once := Sanitize("\x1b]52;c;x\x07")
	if twice := Sanitize(once); twice != once {
		t.Fatalf("sanitising twice changed the result: %q then %q", once, twice)
	}
}
