package pathguard_test

import (
	"path"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/pathguard"
)

func TestCheck_AcceptsCanonicalRelativePaths(t *testing.T) {
	valid := []string{
		"README.md",
		"specs/payments/limits.md",
		"specs/onboarding/kyc-flow.md",
		"docs/Лимиты платежей.md",
		"a/b/c/d/e.md",
		".github/notes.md",
		"specs/..hidden.md",
		"specs/file..md",
	}
	for _, p := range valid {
		t.Run(p, func(t *testing.T) {
			require.NoError(t, pathguard.Check(p))
		})
	}
}

func TestCheck_RejectsUnsafePaths(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{"empty", ""},
		{"absolute", "/etc/passwd"},
		{"parent at start", "../secret.md"},
		{"parent in middle", "specs/../../secret.md"},
		{"parent at end", "specs/.."},
		{"only parent", ".."},
		{"current dir", "."},
		{"leading current dir", "./specs/a.md"},
		{"double slash", "specs//a.md"},
		{"trailing slash", "specs/"},
		{"backslash", `specs\a.md`},
		{"windows traversal", `..\secret.md`},
		{"git dir", ".git/config"},
		{"nested git dir", "specs/.git/config"},
		{"git dir uppercase", ".GIT/config"},
		{"option-like", "-rf.md"},
		{"nul byte", "specs/a\x00.md"},
		{"newline", "specs/a\n.md"},
		{"invalid utf8", "specs/\xff.md"},
		{"too long", strings.Repeat("a/", pathguard.MaxLen/2) + "a.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.ErrorIs(t, pathguard.Check(tt.path), pathguard.ErrInvalid)
		})
	}
}

func TestIsMarkdown(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"a.md", true},
		{"specs/A.MD", true},
		{"a.markdown", false},
		{"a.md.txt", false},
		{"md", false},
		{"specs/image.png", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			require.Equal(t, tt.want, pathguard.IsMarkdown(tt.path))
		})
	}
}

// FuzzCheck states the security property of Check: whatever the input, an
// accepted path is relative, canonical and never leaves the repository root
// or enters .git. Run longer with: go test ./internal/pathguard -fuzz FuzzCheck
func FuzzCheck(f *testing.F) {
	for _, seed := range []string{"README.md", "specs/a.md", "../a.md", "a/../../b", "/abs", ".git/x", "a//b", "-x", `a\b`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, p string) {
		if pathguard.Check(p) != nil {
			return
		}
		if path.IsAbs(p) {
			t.Fatalf("accepted absolute path %q", p)
		}
		if path.Clean(p) != p {
			t.Fatalf("accepted non-canonical path %q", p)
		}
		joined := path.Join("/repo", p)
		if !strings.HasPrefix(joined, "/repo/") {
			t.Fatalf("accepted path %q escapes the root: %q", p, joined)
		}
		for _, seg := range strings.Split(p, "/") {
			if seg == ".." || strings.EqualFold(seg, ".git") {
				t.Fatalf("accepted forbidden segment in %q", p)
			}
		}
	})
}
