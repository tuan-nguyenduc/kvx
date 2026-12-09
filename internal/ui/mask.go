package ui

import "strings"

// Mask replaces every rune of a secret value with a bullet, for display. It
// never returns any part of the original value.
func Mask(s string) string { return strings.Repeat("•", len([]rune(s))) }
