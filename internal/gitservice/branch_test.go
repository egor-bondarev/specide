package gitservice_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/testutil"
)

func TestValidateBranch(t *testing.T) {
	tests := []struct {
		name   string
		branch string
		valid  bool
	}{
		{"simple", "main", true},
		{"with slash", "feature/payments-limits", true},
		{"cyrillic", "задача/лимиты", true},
		{"with dot", "release/1.2", true},
		{"empty", "", false},
		{"option", "--upload-pack=evil", false},
		{"dash", "-x", false},
		{"previous branch shortcut", "@{-1}", false},
		{"reflog syntax", "main@{1}", false},
		{"double dot", "a..b", false},
		{"space", "my branch", false},
		{"tilde", "main~1", false},
		{"caret", "main^", false},
		{"colon", "a:b", false},
		{"lock suffix", "main.lock", false},
		{"trailing slash", "feature/", false},
		{"leading slash", "/main", false},
		{"double slash", "a//b", false},
		{"control char", "a\x01b", false},
		{"HEAD is reserved", "HEAD", false},
		// git itself accepts "@" as a branch name, so we do too.
		{"bare at", "@", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := gitservice.ValidateBranch(context.Background(), testutil.Runner(), tt.branch)
			if tt.valid {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, gitservice.ErrInvalidBranch)
			}
		})
	}
}
