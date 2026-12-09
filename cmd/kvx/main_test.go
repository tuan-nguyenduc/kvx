package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestDebugNeverWritesToStderr guards the rule that makes --debug usable at
// all: the TUI owns the terminal, so a log line on stderr lands on top of the
// panes and shreds the layout.
func TestDebugNeverWritesToStderr(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kvx.log")

	w, cleanup, err := debugWriter(flags{debug: true, logFile: path})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	if w == nil {
		t.Fatal("--debug should produce a writer")
	}
	if f, ok := w.(*os.File); ok && (f == os.Stderr || f == os.Stdout) {
		t.Fatal("the debug log must never be the terminal")
	}

	if _, err := w.Write([]byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	cleanup()

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "hello") {
		t.Fatalf("log file holds %q", body)
	}
}

func TestDebugDefaultsToATempFile(t *testing.T) {
	w, cleanup, err := debugWriter(flags{debug: true})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	f, ok := w.(*os.File)
	if !ok {
		t.Fatalf("want a file, got %T", w)
	}
	if !strings.HasPrefix(f.Name(), os.TempDir()) {
		t.Fatalf("default log should live in the temp dir, got %q", f.Name())
	}
	_ = os.Remove(f.Name())
}

func TestNoDebugMeansNoLogger(t *testing.T) {
	w, cleanup, err := debugWriter(flags{timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if w != nil {
		t.Fatal("without --debug there should be no log writer at all")
	}
}
