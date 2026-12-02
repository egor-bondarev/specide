package gitservice

import (
	"context"
	"errors"
	"strings"
)

// ErrInvalidBranch is wrapped by every error returned from ValidateBranch.
var ErrInvalidBranch = errors.New("invalid branch name")

// ValidateBranch checks that name is a valid branch name according to
// git check-ref-format --branch. Names that git would treat as options or
// expand as revision shortcuts (such as @{-1}) are rejected before git runs.
func ValidateBranch(ctx context.Context, r Runner, name string) error {
	switch {
	case name == "":
		return errors.Join(ErrInvalidBranch, errors.New("branch name is empty"))
	case strings.HasPrefix(name, "-"):
		return errors.Join(ErrInvalidBranch, errors.New("branch name must not start with '-'"))
	case strings.Contains(name, "@{"):
		return errors.Join(ErrInvalidBranch, errors.New("branch name must not contain '@{'"))
	case len(name) > 255:
		return errors.Join(ErrInvalidBranch, errors.New("branch name is too long"))
	}
	if _, err := r.Run(ctx, "", "check-ref-format", "--branch", name); err != nil {
		if exitCode(err) > 0 {
			return errors.Join(ErrInvalidBranch, errors.New("git rejects the branch name"))
		}
		return err
	}
	return nil
}
