package app

import (
	"bytes"
	"strings"
	"testing"
)

// TestRawValueWritesOneLogicalLine is the whole point of the raw dump: the
// value must reach the terminal with no newline inside it, so the terminal
// soft-wraps it and a mouse selection copies it unbroken.
func TestRawValueWritesOneLogicalLine(t *testing.T) {
	const value = "postgresql+asyncpg://dbadmin:fake-pw@pg-example-dev-001.postgres.database.example.invalid:5432/app_agent?sslmode=require&connect_timeout=10"

	var out bytes.Buffer
	r := &rawValue{name: "database-url", value: value}
	r.SetStdout(&out)
	r.SetStdin(strings.NewReader("\n"))
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}

	got := out.String()
	if !strings.Contains(got, value) {
		t.Fatalf("the value must be written whole:\n%s", got)
	}

	// Find the value in the output and prove it is unbroken there.
	idx := strings.Index(got, value)
	if strings.ContainsRune(value, '\n') {
		t.Fatal("test fixture is wrong: the value itself must not contain a newline")
	}
	segment := got[idx : idx+len(value)]
	if strings.ContainsRune(segment, '\n') {
		t.Fatal("the value was written with a newline inside it; the terminal would hard-wrap")
	}

	if !strings.Contains(got, "database-url") {
		t.Error("the dump should say which secret it is")
	}
	if !strings.Contains(got, "press Enter") {
		t.Error("the dump should say how to get back")
	}
}

func TestRawValueWaitsForEnter(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader("\n")
	r := &rawValue{name: "x", value: "y"}
	r.SetStdout(&out)
	r.SetStdin(in)
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	if in.Len() != 0 {
		t.Fatal("Run should consume the Enter that dismisses it")
	}
}

func TestPrintReMasksOnReturn(t *testing.T) {
	d := browse(t)
	d.key("tab")
	d.key("v") // long value: opens the wide view
	d.send(rawValueDoneMsg{})

	if d.m.detail.Revealed() {
		t.Fatal("returning from the raw dump must re-mask the value")
	}
	if d.m.mode != modeBrowse {
		t.Fatal("returning should show the panes again")
	}
	d.assertNotContains(knownFakeValues...)
}
