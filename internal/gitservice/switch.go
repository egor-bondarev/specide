package gitservice

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

var (
	// ErrBranchExists means a branch with that name is already in the clone or
	// on the remote.
	ErrBranchExists = errors.New("branch already exists")
	// ErrSwitchConflict is wrapped by ConflictError.
	ErrSwitchConflict = errors.New("uncommitted changes conflict with the branch")
)

// ConflictError lists the uncommitted files that the other branch would
// overwrite. git refuses such a switch and the clone stays as it was.
type ConflictError struct {
	Files []string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("%s: %s", ErrSwitchConflict, strings.Join(e.Files, ", "))
}

func (e *ConflictError) Unwrap() error { return ErrSwitchConflict }

// Branches lists the local branches of the clone of user, sorted by name.
// A branch created in the clone and not pushed yet is only here.
func (c *Clones) Branches(ctx context.Context, user int64) ([]Branch, error) {
	cl, err := c.open(ctx, user)
	if err != nil {
		return nil, err
	}
	defer cl.mu.Unlock()
	out, err := c.mirror.git.Run(ctx, cl.dir, "for-each-ref", "--format=%(refname:strip=2)%00%(objectname)", "refs/heads/")
	if err != nil {
		return nil, fmt.Errorf("list clone branches: %w", err)
	}
	var list []Branch
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		name, commit, ok := strings.Cut(line, "\x00")
		if !ok {
			return nil, fmt.Errorf("list clone branches: unexpected line %q", line)
		}
		list = append(list, Branch{Name: name, Commit: commit})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

// SwitchBranch checks out branch in the clone of user. Uncommitted changes
// move along when they do not touch files that differ between the branches;
// otherwise nothing changes and a *ConflictError lists those files. A branch
// that is only on the remote is fetched from the mirror and tracks origin.
func (c *Clones) SwitchBranch(ctx context.Context, user int64, branch string) (Status, error) {
	if err := ValidateBranch(ctx, c.mirror.git, branch); err != nil {
		return Status{}, err
	}
	cl, err := c.open(ctx, user)
	if err != nil {
		return Status{}, err
	}
	defer cl.mu.Unlock()
	local, err := c.hasLocal(ctx, cl, branch)
	if err != nil {
		return Status{}, err
	}
	args := []string{"switch", "--quiet", "--no-guess", branch}
	if !local {
		if _, err := c.mirror.resolve(ctx, branch); err != nil {
			return Status{}, err
		}
		remote := "refs/remotes/origin/" + branch
		if _, err := c.mirror.git.Run(ctx, cl.dir, "fetch", "--quiet", "--no-tags", "--end-of-options", c.mirror.dir, "+refs/heads/"+branch+":"+remote); err != nil {
			return Status{}, fmt.Errorf("fetch branch: %w", err)
		}
		args = []string{"switch", "--quiet", "--create", branch, "--track", remote}
	}
	if _, err := c.mirror.git.Run(ctx, cl.dir, args...); err != nil {
		if files := overwritten(err); len(files) > 0 {
			return Status{}, &ConflictError{Files: files}
		}
		return Status{}, fmt.Errorf("switch branch: %w", err)
	}
	return c.status(ctx, cl)
}

// CreateBranch creates branch from HEAD of the clone of user and checks it
// out; uncommitted changes move along. The name must be new both in the clone
// and on the remote.
func (c *Clones) CreateBranch(ctx context.Context, user int64, branch string) (Status, error) {
	if err := ValidateBranch(ctx, c.mirror.git, branch); err != nil {
		return Status{}, err
	}
	cl, err := c.open(ctx, user)
	if err != nil {
		return Status{}, err
	}
	defer cl.mu.Unlock()
	local, err := c.hasLocal(ctx, cl, branch)
	if err != nil {
		return Status{}, err
	}
	if local {
		return Status{}, ErrBranchExists
	}
	switch _, err := c.mirror.resolve(ctx, branch); {
	case err == nil:
		return Status{}, ErrBranchExists
	case !errors.Is(err, ErrBranchNotFound):
		return Status{}, err
	}
	// --no-track: the upstream appears with the first push.
	if _, err := c.mirror.git.Run(ctx, cl.dir, "switch", "--quiet", "--no-track", "--create", branch); err != nil {
		return Status{}, fmt.Errorf("create branch: %w", err)
	}
	return c.status(ctx, cl)
}

func (c *Clones) hasLocal(ctx context.Context, cl *clone, branch string) (bool, error) {
	_, err := c.mirror.git.Run(ctx, cl.dir, "rev-parse", "--verify", "--quiet", "--end-of-options", "refs/heads/"+branch)
	switch {
	case err == nil:
		return true, nil
	case exitCode(err) == 1:
		return false, nil
	default:
		return false, fmt.Errorf("look up branch: %w", err)
	}
}

// overwritten returns the files git names when it refuses a checkout that
// would overwrite local changes. With LC_ALL=C git prints each of them on its
// own line after a tab, unquoted.
func overwritten(err error) []string {
	var gitErr *Error
	if !errors.As(err, &gitErr) || !strings.Contains(gitErr.Stderr, "would be overwritten by checkout") {
		return nil
	}
	var files []string
	for _, line := range strings.Split(gitErr.Stderr, "\n") {
		if name, ok := strings.CutPrefix(line, "\t"); ok && name != "" {
			files = append(files, name)
		}
	}
	return files
}
