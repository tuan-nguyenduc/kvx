package clipboard

import (
	"strings"
	"testing"
)

func TestSequence(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", "\x1b]52;c;\x07"},
		{"hello", "\x1b]52;c;aGVsbG8=\x07"},
		{"a b\nc", "\x1b]52;c;YSBiCmM=\x07"},
		{"héllo ✓", "\x1b]52;c;aMOpbGxvIOKckw==\x07"},
	} {
		if got := Sequence(tc.in); got != tc.want {
			t.Errorf("Sequence(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSequenceNeverContainsPlaintext(t *testing.T) {
	const secret = "super-secret-value"
	if strings.Contains(Sequence(secret), secret) {
		t.Fatal("OSC 52 payload must be base64, not plaintext")
	}
}

func TestClearSequence(t *testing.T) {
	if ClearSequence() != Sequence("") {
		t.Fatal("ClearSequence must equal Sequence(\"\")")
	}
}

func TestCopyWritesToWriter(t *testing.T) {
	var sb strings.Builder
	if err := Copy(&sb, "x"); err != nil {
		t.Fatal(err)
	}
	if sb.String() != Sequence("x") {
		t.Fatalf("got %q", sb.String())
	}
	sb.Reset()
	if err := Clear(&sb); err != nil {
		t.Fatal(err)
	}
	if sb.String() != ClearSequence() {
		t.Fatalf("got %q", sb.String())
	}
}

func TestRedact(t *testing.T) {
	if got := Redact("abc"); got != "•••" {
		t.Errorf("got %q", got)
	}
	if got := Redact("héllo"); got != "•••••" {
		t.Errorf("multi-byte runes must count once each, got %q", got)
	}
	if got := Redact(""); got != "" {
		t.Errorf("got %q", got)
	}
}
