// Package config reads server configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"time"
)

// Config is the server configuration.
type Config struct {
	// Listen is the TCP address the HTTP server binds to.
	Listen string
	// DataDir holds the mirror, user clones and the database.
	DataDir string
	// RemoteURL is the git remote: an SSH or HTTPS URL, or a local path.
	RemoteURL string
	// SSHKeyPath is the private key used for SSH remotes; empty means the
	// default SSH configuration of the server user.
	SSHKeyPath string
	// FetchInterval is how often the mirror fetches the remote.
	FetchInterval time.Duration
	// CookieSecure marks the session cookie Secure; turn it on behind HTTPS.
	CookieSecure bool
}

// DBPath is the SQLite database with users and sessions.
func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "specide.db")
}

// MirrorDir is where the bare mirror of the remote lives.
func (c Config) MirrorDir() string {
	return filepath.Join(c.DataDir, "mirror.git")
}

// ClonesDir holds the working clones of editors, one directory per user.
func (c Config) ClonesDir() string {
	return filepath.Join(c.DataDir, "users")
}

// Load builds a Config from getenv, usually os.Getenv. It does not require
// SPECIDE_REMOTE_URL: `specide user add` needs only the data directory.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Listen:        "127.0.0.1:8080",
		DataDir:       "data",
		RemoteURL:     getenv("SPECIDE_REMOTE_URL"),
		SSHKeyPath:    getenv("SPECIDE_SSH_KEY_PATH"),
		FetchInterval: time.Minute,
	}
	if v := getenv("SPECIDE_LISTEN"); v != "" {
		cfg.Listen = v
	}
	if v := getenv("SPECIDE_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := getenv("SPECIDE_FETCH_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("SPECIDE_FETCH_INTERVAL: %w", err)
		}
		if d < time.Second {
			return Config{}, errors.New("SPECIDE_FETCH_INTERVAL must be at least 1s")
		}
		cfg.FetchInterval = d
	}
	if v := getenv("SPECIDE_COOKIE_SECURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("SPECIDE_COOKIE_SECURE: %w", err)
		}
		cfg.CookieSecure = b
	}
	return cfg, nil
}
