package app

import (
	"strings"
	"testing"
)

func TestClipboardWarning(t *testing.T) {
	if got := clipboardWarning("Apple_Terminal"); got == "" {
		t.Fatal("macOS Terminal does not support OSC 52 and should be called out")
	}
	// Terminals that do support it, and unknown ones, must not be nagged.
	for _, term := range []string{"", "iTerm.app", "WezTerm", "ghostty", "vscode", "tmux"} {
		if got := clipboardWarning(term); got != "" {
			t.Errorf("clipboardWarning(%q) = %q, want no warning", term, got)
		}
	}
}

func TestCopyWarnsInATerminalThatCannotPaste(t *testing.T) {
	d := newDriver(t, Options{
		Subscription: "contoso-dev", Vault: "kv-app-dev",
		TermProgram: "Apple_Terminal",
	})
	d.key("tab")
	d.key("c") // fetch
	d.key("c") // copy

	view := d.view()
	if !strings.Contains(view, "macOS Terminal") {
		t.Fatalf("the notice should say why nothing will paste:\n%s", view)
	}
	if strings.Contains(view, "Sent") {
		t.Fatal("it must not claim the value was sent to a clipboard that ignores it")
	}
}

func TestCopyStillSendsTheSequenceDespiteTheWarning(t *testing.T) {
	// The warning is a guess from $TERM_PROGRAM; the copy is not conditional
	// on it, so a wrong guess never costs the user a working copy.
	d := newDriver(t, Options{
		Subscription: "contoso-dev", Vault: "kv-app-dev",
		TermProgram: "Apple_Terminal",
	})
	d.key("tab")
	d.key("v")
	d.key("esc")

	_, cmd := d.m.Update(keyPress("c"))
	if got := collectClipboard(cmd); got == "" {
		t.Fatal("the OSC 52 sequence must still be sent")
	}
}
