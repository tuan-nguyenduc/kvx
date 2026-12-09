// Package config loads the optional kvx config file. Every field is optional
// and a missing file is not an error.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// Config mirrors config.yaml. Secret values are never stored here, or
// anywhere else on disk.
type Config struct {
	DefaultSubscription string        `yaml:"default_subscription"`
	FavoriteVaults      []string      `yaml:"favorite_vaults"`
	Timeout             time.Duration `yaml:"timeout"`
	ClipboardClearAfter time.Duration `yaml:"clipboard_clear_after"`
}

// Default is the configuration used when no file is present.
func Default() Config {
	return Config{Timeout: 15 * time.Second, ClipboardClearAfter: 30 * time.Second}
}

// Path returns the config file location: $XDG_CONFIG_HOME/kvx/config.yaml,
// falling back to ~/.config/kvx/config.yaml.
func Path() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "kvx", "config.yaml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "kvx", "config.yaml"), nil
}

// Load reads the config file. A missing file yields Default() and no error;
// a malformed one is an error naming the file.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Default(), err
	}
	return LoadFile(path)
}

// LoadFile reads one config file by path.
func LoadFile(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path) //nolint:gosec // the path is the user's own config
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = Default().Timeout
	}
	if cfg.ClipboardClearAfter < 0 {
		cfg.ClipboardClearAfter = 0
	}
	return cfg, nil
}

// IsFavorite reports whether a vault is pinned in the config.
func (c Config) IsFavorite(vault string) bool {
	for _, v := range c.FavoriteVaults {
		if v == vault {
			return true
		}
	}
	return false
}
