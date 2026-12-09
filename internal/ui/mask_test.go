package ui

import (
	"strings"
	"testing"
)

func TestMask(t *testing.T) {
	const secret = "super-secret-value"
	got := Mask(secret)
	if strings.Contains(got, "secret") || strings.ContainsAny(got, "abcdefghijklmnopqrstuvwxyz") {
		t.Fatalf("mask leaked the value: %q", got)
	}
	if len([]rune(got)) != len([]rune(secret)) {
		t.Fatalf("mask length %d, want %d", len([]rune(got)), len([]rune(secret)))
	}
	if Mask("héllo") != "•••••" {
		t.Fatal("multi-byte runes must count once each")
	}
	if Mask("") != "" {
		t.Fatal("empty value must mask to empty")
	}
}
