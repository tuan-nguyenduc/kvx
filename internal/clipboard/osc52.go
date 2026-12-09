// Package clipboard copies text to the user's terminal clipboard using the
// OSC 52 escape sequence, which works over SSH and Azure Bastion with no X
// server: the terminal emulator does the copying, not this process.
package clipboard

import (
	"encoding/base64"
	"io"
	"strings"
)

// Sequence returns the OSC 52 escape sequence that sets the system clipboard
// to s. An empty s produces the sequence that clears the clipboard.
func Sequence(s string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(s)) + "\x07"
}

// ClearSequence returns the sequence that asks the terminal to clear the
// clipboard. Not every terminal honours it.
func ClearSequence() string { return Sequence("") }

// Copy writes the OSC 52 sequence for s to w (normally the terminal).
func Copy(w io.Writer, s string) error {
	_, err := io.WriteString(w, Sequence(s))
	return err
}

// Clear asks the terminal to empty the clipboard.
func Clear(w io.Writer) error { return Copy(w, "") }

// Redact replaces every rune of s with a bullet, for display. It never
// returns any part of the original value.
func Redact(s string) string { return strings.Repeat("•", len([]rune(s))) }
