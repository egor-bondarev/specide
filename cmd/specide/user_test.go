package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/auth"
	"github.com/egor-bondarev/specide/internal/store"
)

func runUserAdd(t *testing.T, dataDir, password string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	getenv := func(k string) string {
		if k == "SPECIDE_DATA_DIR" {
			return dataDir
		}
		return ""
	}
	err := userAdd(context.Background(), args, strings.NewReader(password+"\n"), &out, getenv)
	return out.String(), err
}

var annaArgs = []string{"--login", "anna", "--name", "Анна Петрова", "--email", "anna@example.com", "--role", "editor"}

func TestUserAdd_CreatesUserWithHashedPassword(t *testing.T) {
	dir := t.TempDir()

	out, err := runUserAdd(t, dir, "s3cret-pass", annaArgs...)

	require.NoError(t, err)
	require.Contains(t, out, "user anna (editor) added")
	db, err := store.Open(context.Background(), filepath.Join(dir, "specide.db"))
	require.NoError(t, err)
	defer db.Close()
	u, err := db.UserByLogin(context.Background(), "anna")
	require.NoError(t, err)
	require.Equal(t, "Анна Петрова", u.Name)
	require.Equal(t, store.Editor, u.Role)
	require.NotContains(t, u.PasswordHash, "s3cret-pass")
	ok, err := auth.CheckPassword(u.PasswordHash, "s3cret-pass")
	require.NoError(t, err)
	require.True(t, ok)
}

func TestUserAdd_DuplicateLogin(t *testing.T) {
	dir := t.TempDir()
	_, err := runUserAdd(t, dir, "s3cret-pass", annaArgs...)
	require.NoError(t, err)

	_, err = runUserAdd(t, dir, "other-pass", annaArgs...)

	require.ErrorIs(t, err, store.ErrUserExists)
}

func TestUserAdd_Rejects(t *testing.T) {
	with := func(flag, value string) []string {
		args := append([]string(nil), annaArgs...)
		for i := range args {
			if args[i] == flag {
				args[i+1] = value
			}
		}
		return args
	}
	tests := []struct {
		name     string
		args     []string
		password string
		wantErr  string
	}{
		{"uppercase login", with("--login", "Anna"), "s3cret-pass", "--login"},
		{"login with space", with("--login", "an na"), "s3cret-pass", "--login"},
		{"login starts with dash", with("--login", "-anna"), "s3cret-pass", "--login"},
		{"empty name", with("--name", "  "), "s3cret-pass", "--name"},
		{"bad email", with("--email", "anna"), "s3cret-pass", "--email"},
		{"email with display name", with("--email", "Anna <anna@example.com>"), "s3cret-pass", "--email"},
		{"unknown role", with("--role", "admin"), "s3cret-pass", "--role"},
		{"short password", annaArgs, "short", "at least 8"},
		{"extra argument", append(append([]string(nil), annaArgs...), "oops"), "s3cret-pass", "unexpected argument"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runUserAdd(t, t.TempDir(), tt.password, tt.args...)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
