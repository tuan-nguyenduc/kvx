package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFileFull(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, `
default_subscription: "contoso-dev"
favorite_vaults: ["kv-app-dev", "kv-shared"]
timeout: 30s
clipboard_clear_after: 10s
`))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		DefaultSubscription: "contoso-dev",
		FavoriteVaults:      []string{"kv-app-dev", "kv-shared"},
		Timeout:             30 * time.Second,
		ClipboardClearAfter: 10 * time.Second,
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadFileMissingIsNotAnError(t *testing.T) {
	cfg, err := LoadFile(filepath.Join(t.TempDir(), "absent.yaml"))
	if err != nil {
		t.Fatalf("a missing config must not be an error: %v", err)
	}
	if !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("got %+v, want defaults", cfg)
	}
}

func TestLoadFileEmptyKeepsDefaults(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timeout != Default().Timeout || cfg.ClipboardClearAfter != Default().ClipboardClearAfter {
		t.Fatalf("got %+v", cfg)
	}
}

func TestLoadFilePartialKeepsOtherDefaults(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, "favorite_vaults: [kv-app-dev]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timeout != 15*time.Second {
		t.Fatalf("timeout = %v, want the default", cfg.Timeout)
	}
	if !cfg.IsFavorite("kv-app-dev") || cfg.IsFavorite("kv-other") {
		t.Fatalf("favorites = %v", cfg.FavoriteVaults)
	}
}

func TestZeroClipboardClearDisablesIt(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, "clipboard_clear_after: 0s\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ClipboardClearAfter != 0 {
		t.Fatalf("0s must disable clearing, got %v", cfg.ClipboardClearAfter)
	}
}

func TestNegativeValuesAreCorrected(t *testing.T) {
	cfg, err := LoadFile(writeFile(t, "timeout: -5s\nclipboard_clear_after: -1s\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timeout != Default().Timeout {
		t.Errorf("a negative timeout must fall back to the default, got %v", cfg.Timeout)
	}
	if cfg.ClipboardClearAfter != 0 {
		t.Errorf("a negative clear delay must disable clearing, got %v", cfg.ClipboardClearAfter)
	}
}

func TestMalformedFileNamesTheFile(t *testing.T) {
	path := writeFile(t, "favorite_vaults: [unclosed\n")
	_, err := LoadFile(path)
	if err == nil {
		t.Fatal("malformed YAML must be an error")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error should name the file, got %v", err)
	}
}

func TestPathFollowsXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg")
	got, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if got != "/tmp/xdg/kvx/config.yaml" {
		t.Fatalf("got %q", got)
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	got, err = Path()
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if want := filepath.Join(home, ".config", "kvx", "config.yaml"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLoadUsesXDGPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "kvx"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kvx", "config.yaml"),
		[]byte("default_subscription: from-xdg\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultSubscription != "from-xdg" {
		t.Fatalf("got %+v", cfg)
	}
}
