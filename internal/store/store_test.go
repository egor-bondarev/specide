package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/store"
)

func open(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "specide.db")
	s, err := store.Open(context.Background(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

var anna = store.User{Login: "anna", Name: "Анна", Email: "anna@example.com", Role: store.Editor, PasswordHash: "h"}

func TestCreateUser_AndFindByLogin(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()

	id, err := s.CreateUser(ctx, anna)
	require.NoError(t, err)

	got, err := s.UserByLogin(ctx, "anna")
	require.NoError(t, err)
	want := anna
	want.ID = id
	require.Equal(t, want, got)
}

func TestCreateUser_DuplicateLogin(t *testing.T) {
	s, _ := open(t)
	_, err := s.CreateUser(context.Background(), anna)
	require.NoError(t, err)

	_, err = s.CreateUser(context.Background(), anna)

	require.ErrorIs(t, err, store.ErrUserExists)
}

func TestCreateUser_UnknownRoleIsRejectedByTheSchema(t *testing.T) {
	s, _ := open(t)
	u := anna
	u.Role = "admin"

	_, err := s.CreateUser(context.Background(), u)

	require.Error(t, err)
}

func TestUserByLogin_Missing(t *testing.T) {
	s, _ := open(t)

	_, err := s.UserByLogin(context.Background(), "nobody")

	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestSession_Lifecycle(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	id, err := s.CreateUser(ctx, anna)
	require.NoError(t, err)
	now := time.Now()
	token := []byte("token-hash")

	require.NoError(t, s.CreateSession(ctx, token, id, now.Add(time.Hour)))

	u, err := s.SessionUser(ctx, token, now)
	require.NoError(t, err)
	require.Equal(t, "anna", u.Login)

	_, err = s.SessionUser(ctx, token, now.Add(2*time.Hour))
	require.ErrorIs(t, err, store.ErrNotFound, "expired session")

	_, err = s.SessionUser(ctx, []byte("other"), now)
	require.ErrorIs(t, err, store.ErrNotFound, "unknown token")

	require.NoError(t, s.DeleteSession(ctx, token))
	_, err = s.SessionUser(ctx, token, now)
	require.ErrorIs(t, err, store.ErrNotFound, "deleted session")
	require.NoError(t, s.DeleteSession(ctx, token), "deleting twice is fine")
}

func TestOpen_ReopenKeepsDataAndSkipsAppliedMigrations(t *testing.T) {
	s, path := open(t)
	_, err := s.CreateUser(context.Background(), anna)
	require.NoError(t, err)
	require.NoError(t, s.Close())

	again, err := store.Open(context.Background(), path)
	require.NoError(t, err)
	defer again.Close()
	_, err = again.UserByLogin(context.Background(), "anna")
	require.NoError(t, err)
}
