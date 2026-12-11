package ui

import (
	"fmt"
	"strings"
	"unicode"
)

// Sanitize makes a string safe to write to a terminal by replacing every
// control character with a visible escape.
//
// Secret values, tags and names are attacker-influenceable: anyone who can
// write to a shared vault can store an escape sequence. Printed raw, that
// sequence is a command to the terminal — it can set the clipboard through
// OSC 52, change the window title, or paint over the screen. Displaying one
// must never execute it.
//
// The result is for display only. The clipboard gets the real bytes: OSC 52
// carries a base64 payload, so an escape inside a value cannot break out.
func Sanitize(s string) string {
	if !HasControl(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == 0x1b:
			b.WriteString(`\x1b`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case !unicode.IsPrint(r):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// HasControl reports whether s holds anything that is not safe to print:
// a control character, or any other non-printable rune.
func HasControl(s string) bool {
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' || r < 0x20 || r == 0x7f || !unicode.IsPrint(r) {
			return true
		}
	}
	return false
}
