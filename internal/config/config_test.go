package config_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/config"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestLoad_Defaults(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SPECIDE_REMOTE_URL": "git@example.com:specs.git"}))

	require.NoError(t, err)
	require.Equal(t, config.Config{
		Listen:        "127.0.0.1:8080",
		DataDir:       "data",
		RemoteURL:     "git@example.com:specs.git",
		FetchInterval: time.Minute,
	}, cfg)
	require.Equal(t, filepath.Join("data", "mirror.git"), cfg.MirrorDir())
	require.Equal(t, filepath.Join("data", "specide.db"), cfg.DBPath())
}

func TestLoad_Overrides(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"SPECIDE_REMOTE_URL":     "https://example.com/specs.git",
		"SPECIDE_LISTEN":         ":9000",
		"SPECIDE_DATA_DIR":       "/var/lib/specide",
		"SPECIDE_SSH_KEY_PATH":   "/run/secrets/deploy_key",
		"SPECIDE_FETCH_INTERVAL": "30s",
		"SPECIDE_COOKIE_SECURE":  "true",
	}))

	require.NoError(t, err)
	require.Equal(t, ":9000", cfg.Listen)
	require.Equal(t, "/var/lib/specide", cfg.DataDir)
	require.Equal(t, "/run/secrets/deploy_key", cfg.SSHKeyPath)
	require.Equal(t, 30*time.Second, cfg.FetchInterval)
	require.True(t, cfg.CookieSecure)
}

func TestLoad_Errors(t *testing.T) {
	tests := []struct {
		name    string
		vars    map[string]string
		wantErr string
	}{
		{"bad interval", map[string]string{"SPECIDE_REMOTE_URL": "r", "SPECIDE_FETCH_INTERVAL": "often"}, "SPECIDE_FETCH_INTERVAL"},
		{"interval too short", map[string]string{"SPECIDE_REMOTE_URL": "r", "SPECIDE_FETCH_INTERVAL": "10ms"}, "at least 1s"},
		{"bad cookie flag", map[string]string{"SPECIDE_COOKIE_SECURE": "yes please"}, "SPECIDE_COOKIE_SECURE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.Load(env(tt.vars))
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
