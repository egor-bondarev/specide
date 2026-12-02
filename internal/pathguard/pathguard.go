// Package pathguard validates file paths that come from API requests before
// they reach git or the file system.
//
// A valid path is relative to the repository root, uses forward slashes and
// is already in canonical form: Check never rewrites a path, it only accepts
// or rejects it. Rejecting non-canonical input (for example "a//b" or "./a")
// keeps one spelling per file, so two requests can never refer to the same
// file under different names.
package pathguard

import (
	"errors"
	"path"
	"strings"
	"unicode/utf8"
)

// MaxLen limits the path length in bytes.
const MaxLen = 1024

// ErrInvalid is wrapped by every error returned from Check.
var ErrInvalid = errors.New("invalid path")

func invalid(reason string) error {
	return errors.Join(ErrInvalid, errors.New(reason))
}

// Check returns nil when p is a safe, canonical, repository-relative path.
func Check(p string) error {
	switch {
	case p == "":
		return invalid("path is empty")
	case len(p) > MaxLen:
		return invalid("path is too long")
	case !utf8.ValidString(p):
		return invalid("path is not valid UTF-8")
	case strings.HasPrefix(p, "/"):
		return invalid("path must be relative")
	case strings.Contains(p, `\`):
		return invalid("path must use forward slashes")
	case strings.HasPrefix(p, "-"):
		return invalid("path must not start with '-'")
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return invalid("path contains control characters")
		}
	}
	if path.Clean(p) != p {
		return invalid("path is not in canonical form")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." || seg == "." {
			return invalid("path must not contain '.' or '..' segments")
		}
		if strings.EqualFold(seg, ".git") {
			return invalid("path must not point into .git")
		}
	}
	return nil
}

// IsMarkdown reports whether p names a markdown file.
func IsMarkdown(p string) bool {
	return strings.EqualFold(path.Ext(p), ".md")
}
