package auth_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/auth"
)

func TestPassword_RoundTrip(t *testing.T) {
	hash, err := auth.HashPassword("correct horse")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$"), hash)

	ok, err := auth.CheckPassword(hash, "correct horse")
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = auth.CheckPassword(hash, "correct horse ")
	require.NoError(t, err)
	require.False(t, ok)
}

func TestPassword_SaltMakesEveryHashDifferent(t *testing.T) {
	a, err := auth.HashPassword("same")
	require.NoError(t, err)
	b, err := auth.HashPassword("same")
	require.NoError(t, err)

	require.NotEqual(t, a, b)
}

func TestCheckPassword_MalformedHash(t *testing.T) {
	for _, hash := range []string{
		"",
		"plain-text-password",
		"$2a$10$bcrypthashbcrypthashbcrypthashbcrypthashbcrypthash",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=x,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$!!$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$",
	} {
		ok, err := auth.CheckPassword(hash, "anything")
		require.Error(t, err, hash)
		require.False(t, ok)
	}
}

func TestToken_IsRandomAndHashed(t *testing.T) {
	a, b := auth.NewToken(), auth.NewToken()

	require.NotEqual(t, a, b)
	require.GreaterOrEqual(t, len(a), 26, "at least 128 bits of entropy")
	require.Len(t, auth.HashToken(a), 32)
	require.Equal(t, auth.HashToken(a), auth.HashToken(a))
	require.NotEqual(t, auth.HashToken(a), auth.HashToken(b))
}
