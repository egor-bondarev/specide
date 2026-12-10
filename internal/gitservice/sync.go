package gitservice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	// ErrPushRejected means the remote branch has commits the clone does not
	// have: pull first.
	ErrPushRejected = errors.New("push rejected: the remote branch has new commits")
	// ErrPushDenied means the remote refused the push itself, for example a
	// protected branch or a server hook; pulling does not help.
	ErrPushDenied = errors.New("push denied by the remote")
	// ErrUncommittedChanges means pull needs a clean working tree.
	ErrUncommittedChanges = errors.New("uncommitted changes: commit or restore them first")
	// ErrRemoteUnavailable means git could not reach the remote or was not
	// let in: network, address or key.
	ErrRemoteUnavailable = errors.New("remote repository is unavailable")
	// ErrPullConflict is wrapped by PullConflictError.
	ErrPullConflict = errors.New("local commits conflict with the remote branch")
)

// PullConflictError lists the files where local commits and the remote branch
// changed the same lines. The pull is undone, the clone stays as it was.
type PullConflictError struct {
	Files []string
}

func (e *PullConflictError) Error() string {
	return fmt.Sprintf("%s: %s", ErrPullConflict, strings.Join(e.Files, ", "))
}

func (e *PullConflictError) Unwrap() error { return ErrPullConflict }

// Fetch syncs the mirror with the remote and brings the clone of user up to
// date with it, so Status counts commits to pull. The working tree is not
// touched.
func (c *Clones) Fetch(ctx context.Context, user int64) (Status, error) {
	cl, err := c.open(ctx, user)
	if err != nil {
		return Status{}, err
	}
	defer cl.mu.Unlock()
	if err := c.fetch(ctx, cl); err != nil {
		return Status{}, err
	}
	return c.status(ctx, cl)
}

// fetch goes to the network once, for the mirror; the clone then fetches from
// the mirror on disk.
func (c *Clones) fetch(ctx context.Context, cl *clone) error {
	if err := c.mirror.Sync(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrRemoteUnavailable, err)
	}
	if _, err := c.mirror.git.Run(ctx, cl.dir, "fetch", "--quiet", "--prune", "--no-tags", "--end-of-options", c.mirror.dir, "+refs/heads/*:refs/remotes/origin/*"); err != nil {
		return fmt.Errorf("fetch clone: %w", err)
	}
	return nil
}

// Push sends the commits of the checked-out branch to the remote and makes
// the remote branch its upstream. Uncommitted changes stay in the clone.
// When someone pushed first the answer is ErrPushRejected; when the remote
// refuses the branch, ErrPushDenied.
func (c *Clones) Push(ctx context.Context, user int64) (Status, error) {
	cl, err := c.open(ctx, user)
	if err != nil {
		return Status{}, err
	}
	defer cl.mu.Unlock()
	// --no-verify: hooks of the server's git config are not the analyst's.
	if _, err := c.mirror.git.Run(ctx, cl.dir, "push", "--quiet", "--no-verify", "--set-upstream", "origin", "HEAD"); err != nil {
		var gitErr *Error
		switch {
		case !errors.As(err, &gitErr):
			return Status{}, fmt.Errorf("push: %w", err)
		case strings.Contains(gitErr.Stderr, "! [remote rejected]"):
			return Status{}, fmt.Errorf("%w: %s", ErrPushDenied, remoteMessage(gitErr.Stderr))
		case strings.Contains(gitErr.Stderr, "! [rejected]"):
			return Status{}, ErrPushRejected
		default:
			return Status{}, fmt.Errorf("%w: push: %w", ErrRemoteUnavailable, err)
		}
	}
	// Viewers read the mirror: let them see the push right away.
	if err := c.fetch(ctx, cl); err != nil {
		return Status{}, err
	}
	return c.status(ctx, cl)
}

// Pull fetches and puts the local commits of the checked-out branch on top of
// its remote branch, without merge commits. It needs a clean working tree.
// When local and remote commits change the same lines, the rebase is undone
// and a *PullConflictError lists the files. A branch with no upstream has
// nothing to pull.
func (c *Clones) Pull(ctx context.Context, user int64) (Status, error) {
	cl, err := c.open(ctx, user)
	if err != nil {
		return Status{}, err
	}
	defer cl.mu.Unlock()
	st, err := c.status(ctx, cl)
	if err != nil {
		return Status{}, err
	}
	if len(st.Files) > 0 {
		return Status{}, ErrUncommittedChanges
	}
	if err := c.fetch(ctx, cl); err != nil {
		return Status{}, err
	}
	if st, err = c.status(ctx, cl); err != nil || st.Upstream == "" || st.Behind == 0 {
		return st, err
	}
	git := c.mirror.git
	git.Env = append(slices.Clone(git.Env), "GIT_COMMITTER_NAME="+CommitterName, "GIT_COMMITTER_EMAIL="+CommitterEmail)
	if _, err := git.Run(ctx, cl.dir, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
		"rebase", "--quiet", "--no-autostash", "--end-of-options", "refs/remotes/"+st.Upstream); err != nil {
		return Status{}, c.abortRebase(ctx, cl, err)
	}
	return c.status(ctx, cl)
}

// abortRebase undoes a failed rebase and turns a conflict into a
// *PullConflictError.
func (c *Clones) abortRebase(ctx context.Context, cl *clone, err error) error {
	git := c.mirror.git
	out, derr := git.Run(ctx, cl.dir, "diff", "--name-only", "--diff-filter=U", "-z")
	var files []string
	if derr == nil {
		for _, f := range strings.Split(string(out), "\x00") {
			if f != "" {
				files = append(files, f)
			}
		}
	}
	if _, aerr := git.Run(ctx, cl.dir, "rebase", "--abort"); aerr != nil {
		return fmt.Errorf("pull: %w; abort rebase: %v", err, aerr)
	}
	if len(files) > 0 {
		return &PullConflictError{Files: files}
	}
	return fmt.Errorf("pull: %w", err)
}

// remoteMessage keeps the lines the remote printed ("remote: ..."), the
// reason it gave for refusing a push.
func remoteMessage(stderr string) string {
	var lines []string
	for _, line := range strings.Split(stderr, "\n") {
		if msg, ok := strings.CutPrefix(line, "remote: "); ok && strings.TrimSpace(msg) != "" {
			lines = append(lines, strings.TrimSpace(msg))
		}
	}
	return strings.Join(lines, "; ")
}
