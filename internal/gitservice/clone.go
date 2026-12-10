package gitservice

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

var (
	// ErrNotCheckedOut means the branch is not the one checked out in the
	// clone; the caller reads it from the mirror instead.
	ErrNotCheckedOut = errors.New("branch is not checked out in the clone")
	// ErrFileChanged means the file on disk is not the version the edit was
	// based on: another tab saved it first.
	ErrFileChanged = errors.New("file changed since it was read")
	// ErrInvalidCommit means the commit request itself is wrong: no message or no files.
	ErrInvalidCommit = errors.New("invalid commit")
)

// Committer is who git records as the committer; the author is the user.
const (
	CommitterName  = "Spec IDE"
	CommitterEmail = "specide@localhost"
)

// MaxCommitMessage limits the commit message, in bytes.
const MaxCommitMessage = 10_000

// File states reported by Status.
const (
	StateModified = "modified"
	StateAdded    = "added"
	StateDeleted  = "deleted"
)

// ChangedFile is a file with uncommitted changes. Blob is the hash of the
// file on disk, empty for a deleted file.
type ChangedFile struct {
	Path  string
	State string
	Blob  string
}

// Author is the user a commit is made for.
type Author struct {
	Name  string
	Email string
}

// Status is the checked-out branch of a clone, how it stands against the
// remote as of the last fetch, and its uncommitted changes. Upstream is empty
// for a branch that was never pushed; Ahead then counts commits that are on
// no remote branch.
type Status struct {
	Branch   string
	Upstream string
	Ahead    int
	Behind   int
	Files    []ChangedFile
}

// Clones holds the working clones of editors, one per user, created from the
// mirror on first use.
type Clones struct {
	mirror    *Mirror
	root      string
	remoteURL string

	mu     sync.Mutex
	clones map[int64]*clone
}

// NewClones keeps clones under root/<user id>/repo. Their origin points at
// remoteURL, not at the mirror they were cloned from.
func NewClones(mirror *Mirror, root, remoteURL string) *Clones {
	return &Clones{mirror: mirror, root: root, remoteURL: remoteURL, clones: map[int64]*clone{}}
}

type clone struct {
	mu    sync.Mutex
	dir   string
	ready bool
}

// open returns the clone of user, locked; the caller must unlock it.
func (c *Clones) open(ctx context.Context, user int64) (*clone, error) {
	c.mu.Lock()
	cl, ok := c.clones[user]
	if !ok {
		cl = &clone{dir: filepath.Join(c.root, strconv.FormatInt(user, 10), "repo")}
		c.clones[user] = cl
	}
	c.mu.Unlock()

	cl.mu.Lock()
	if err := c.ensure(ctx, cl); err != nil {
		cl.mu.Unlock()
		return nil, err
	}
	return cl, nil
}

// ensure creates the clone on disk unless it exists. It clones into a
// temporary directory first, so a crash never leaves a half-made clone.
func (c *Clones) ensure(ctx context.Context, cl *clone) error {
	if cl.ready {
		return nil
	}
	if _, err := os.Stat(filepath.Join(cl.dir, ".git")); err == nil {
		cl.ready = true
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat clone: %w", err)
	}
	tmp := cl.dir + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return fmt.Errorf("remove stale clone: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(cl.dir), 0o755); err != nil {
		return fmt.Errorf("create clone parent: %w", err)
	}
	git := c.mirror.git
	if _, err := git.Run(ctx, "", "clone", "--quiet", "--end-of-options", c.mirror.dir, tmp); err != nil {
		return fmt.Errorf("create clone: %w", err)
	}
	if _, err := git.Run(ctx, tmp, "remote", "set-url", "--end-of-options", "origin", c.remoteURL); err != nil {
		return fmt.Errorf("create clone: %w", err)
	}
	if err := os.Rename(tmp, cl.dir); err != nil {
		return fmt.Errorf("create clone: %w", err)
	}
	cl.ready = true
	return nil
}

// ListFiles lists markdown files of branch when it is checked out in the
// clone of user, and returns ErrNotCheckedOut otherwise.
func (c *Clones) ListFiles(ctx context.Context, user int64, branch string) (Tree, error) {
	cl, err := c.open(ctx, user)
	if err != nil {
		return Tree{}, err
	}
	defer cl.mu.Unlock()
	commit, err := c.checkedOut(ctx, cl, branch)
	if err != nil {
		return Tree{}, err
	}
	// shortcut: lists HEAD, not the working tree; fine while files can only be edited, switch to ls-files when they can be created or deleted.
	files, err := listMarkdown(ctx, c.mirror.git, cl.dir, commit)
	if err != nil {
		return Tree{}, err
	}
	return Tree{Branch: branch, Commit: commit, Files: files}, nil
}

// ReadFile reads path from the working tree of the clone of user, with
// unsaved-to-git edits, when branch is checked out there.
func (c *Clones) ReadFile(ctx context.Context, user int64, branch, path string) (File, error) {
	if err := checkMarkdownPath(path); err != nil {
		return File{}, err
	}
	cl, err := c.open(ctx, user)
	if err != nil {
		return File{}, err
	}
	defer cl.mu.Unlock()
	if _, err := c.checkedOut(ctx, cl, branch); err != nil {
		return File{}, err
	}
	return c.read(ctx, cl, branch, path)
}

// WriteFile replaces the content of path in the working tree of the clone of
// user. baseBlob is the blob the edit started from; when the file on disk is
// different, nothing is written and ErrFileChanged is returned. The file is
// written to a temporary file and renamed, so a reader never sees half of it.
func (c *Clones) WriteFile(ctx context.Context, user int64, path, content, baseBlob string) (File, error) {
	if err := checkMarkdownPath(path); err != nil {
		return File{}, err
	}
	if err := checkSize(len(content)); err != nil {
		return File{}, err
	}
	if err := checkUTF8([]byte(content)); err != nil {
		return File{}, err
	}
	cl, err := c.open(ctx, user)
	if err != nil {
		return File{}, err
	}
	defer cl.mu.Unlock()
	branch, err := c.branch(ctx, cl)
	if err != nil {
		return File{}, err
	}
	cur, err := c.read(ctx, cl, branch, path)
	if err != nil {
		return File{}, err
	}
	if cur.Blob != baseBlob {
		return File{}, ErrFileChanged
	}
	if err := writeAtomic(cl.dir, path, []byte(content)); err != nil {
		return File{}, err
	}
	return c.read(ctx, cl, branch, path)
}

// Restore discards uncommitted changes of path in the clone of user and
// returns the file as it is in HEAD.
func (c *Clones) Restore(ctx context.Context, user int64, path string) (File, error) {
	if err := checkMarkdownPath(path); err != nil {
		return File{}, err
	}
	cl, err := c.open(ctx, user)
	if err != nil {
		return File{}, err
	}
	defer cl.mu.Unlock()
	branch, err := c.branch(ctx, cl)
	if err != nil {
		return File{}, err
	}
	git := c.mirror.git
	if _, err := lookupFile(ctx, git, cl.dir, "HEAD", path); err != nil {
		return File{}, err
	}
	if _, err := git.Run(ctx, cl.dir, "restore", "--source=HEAD", "--staged", "--worktree", "--", path); err != nil {
		return File{}, fmt.Errorf("restore file: %w", err)
	}
	return c.read(ctx, cl, branch, path)
}

// Status returns the checked-out branch of the clone of user and its
// uncommitted changes.
func (c *Clones) Status(ctx context.Context, user int64) (Status, error) {
	cl, err := c.open(ctx, user)
	if err != nil {
		return Status{}, err
	}
	defer cl.mu.Unlock()
	return c.status(ctx, cl)
}

func (c *Clones) status(ctx context.Context, cl *clone) (Status, error) {
	out, err := c.mirror.git.Run(ctx, cl.dir, "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all")
	if err != nil {
		return Status{}, fmt.Errorf("status: %w", err)
	}
	st, err := parseStatus(out)
	if err != nil {
		return Status{}, err
	}
	if st.Upstream == "" {
		out, err := c.mirror.git.Run(ctx, cl.dir, "rev-list", "--count", "HEAD", "--not", "--remotes=origin")
		if err != nil {
			return Status{}, fmt.Errorf("count unpushed commits: %w", err)
		}
		if st.Ahead, err = strconv.Atoi(strings.TrimSpace(string(out))); err != nil {
			return Status{}, fmt.Errorf("count unpushed commits: %w", err)
		}
	}
	var present []int
	args := []string{"hash-object", "--no-filters", "--"}
	for i, f := range st.Files {
		if f.State != StateDeleted {
			present = append(present, i)
			args = append(args, f.Path)
		}
	}
	if len(present) == 0 {
		return st, nil
	}
	out, err = c.mirror.git.Run(ctx, cl.dir, args...)
	if err != nil {
		return Status{}, fmt.Errorf("hash changed files: %w", err)
	}
	blobs := strings.Fields(string(out))
	if len(blobs) != len(present) {
		return Status{}, fmt.Errorf("hash changed files: got %d hashes for %d files", len(blobs), len(present))
	}
	for k, i := range present {
		st.Files[i].Blob = blobs[k]
	}
	return st, nil
}

// ReadCommitted reads path as committed at HEAD of the clone of user, the
// base of a diff, when branch is checked out there.
func (c *Clones) ReadCommitted(ctx context.Context, user int64, branch, path string) (File, error) {
	if err := checkMarkdownPath(path); err != nil {
		return File{}, err
	}
	cl, err := c.open(ctx, user)
	if err != nil {
		return File{}, err
	}
	defer cl.mu.Unlock()
	commit, err := c.checkedOut(ctx, cl, branch)
	if err != nil {
		return File{}, err
	}
	return readCommitted(ctx, c.mirror.git, cl.dir, commit, branch, path)
}

// CommitFile is a file to commit and the blob the user saw in the diff.
type CommitFile struct {
	Path string
	Blob string
}

// Commit commits the selected files of the clone of user and returns the new
// commit. Every file must still be in the state the user saw: its status blob
// equals Blob (empty for a deleted file), otherwise ErrFileChanged. Other
// changed files stay uncommitted.
func (c *Clones) Commit(ctx context.Context, user int64, author Author, message string, files []CommitFile) (string, error) {
	message = strings.TrimSpace(message)
	switch {
	case message == "":
		return "", fmt.Errorf("%w: the message is empty", ErrInvalidCommit)
	case len(message) > MaxCommitMessage:
		return "", fmt.Errorf("%w: the message is longer than %d bytes", ErrInvalidCommit, MaxCommitMessage)
	case len(files) == 0:
		return "", fmt.Errorf("%w: no files selected", ErrInvalidCommit)
	}
	for _, f := range files {
		if err := checkMarkdownPath(f.Path); err != nil {
			return "", err
		}
	}
	cl, err := c.open(ctx, user)
	if err != nil {
		return "", err
	}
	defer cl.mu.Unlock()
	st, err := c.status(ctx, cl)
	if err != nil {
		return "", err
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		i := slices.IndexFunc(st.Files, func(cf ChangedFile) bool { return cf.Path == f.Path })
		if i < 0 || st.Files[i].Blob != f.Blob {
			return "", fmt.Errorf("%w: %s", ErrFileChanged, f.Path)
		}
		paths = append(paths, f.Path)
	}

	git := c.mirror.git
	git.Env = append(slices.Clone(git.Env),
		"GIT_AUTHOR_NAME="+author.Name, "GIT_AUTHOR_EMAIL="+author.Email,
		"GIT_COMMITTER_NAME="+CommitterName, "GIT_COMMITTER_EMAIL="+CommitterEmail,
	)
	// The index belongs to the server: start from HEAD so only the selected files go in.
	if _, err := git.Run(ctx, cl.dir, "reset", "--quiet"); err != nil {
		return "", fmt.Errorf("commit: %w", err)
	}
	if _, err := git.Run(ctx, cl.dir, append([]string{"add", "--all", "--"}, paths...)...); err != nil {
		return "", c.abortCommit(ctx, cl, err)
	}
	// Hooks and signing come from the server's git config, not from the analyst: keep them out.
	if _, err := git.Run(ctx, cl.dir, "-c", "commit.gpgsign=false", "commit", "--quiet", "--no-verify", "--message="+message); err != nil {
		return "", c.abortCommit(ctx, cl, err)
	}
	out, err := git.Run(ctx, cl.dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", fmt.Errorf("commit: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// abortCommit empties the index after a failed commit and returns err.
func (c *Clones) abortCommit(ctx context.Context, cl *clone, err error) error {
	if _, rerr := c.mirror.git.Run(ctx, cl.dir, "reset", "--quiet"); rerr != nil {
		return fmt.Errorf("commit: %w; reset index: %v", err, rerr)
	}
	return fmt.Errorf("commit: %w", err)
}

// parseStatus parses `git status --porcelain=v2 --branch -z`.
func parseStatus(out []byte) (Status, error) {
	st := Status{Files: []ChangedFile{}}
	recs := bytes.Split(out, []byte{0})
	for i := 0; i < len(recs); i++ {
		rec := string(recs[i])
		switch {
		case rec == "":
		case strings.HasPrefix(rec, "# branch.head "):
			st.Branch = strings.TrimPrefix(rec, "# branch.head ")
		case strings.HasPrefix(rec, "# branch.upstream "):
			st.Upstream = strings.TrimPrefix(rec, "# branch.upstream ")
		case strings.HasPrefix(rec, "# branch.ab "):
			if _, err := fmt.Sscanf(rec, "# branch.ab +%d -%d", &st.Ahead, &st.Behind); err != nil {
				return Status{}, fmt.Errorf("status: unexpected record %q", rec)
			}
		case strings.HasPrefix(rec, "# "):
		case strings.HasPrefix(rec, "? "):
			st.Files = append(st.Files, ChangedFile{Path: rec[2:], State: StateAdded})
		case strings.HasPrefix(rec, "1 "), strings.HasPrefix(rec, "2 "):
			// "1 XY sub mH mI mW hH hI path"; a rename ("2 ...") has one more
			// field and its original path in the next record.
			n := 9
			if rec[0] == '2' {
				n = 10
				i++
			}
			f := strings.SplitN(rec, " ", n)
			if len(f) != n {
				return Status{}, fmt.Errorf("status: unexpected record %q", rec)
			}
			st.Files = append(st.Files, ChangedFile{Path: f[n-1], State: changeState(f[1])})
		default:
			return Status{}, fmt.Errorf("status: unexpected record %q", rec)
		}
	}
	return st, nil
}

// changeState maps the XY column of porcelain v2 to a file state. The
// server never leaves anything staged, so both columns mean the same.
func changeState(xy string) string {
	switch {
	case strings.ContainsRune(xy, 'D'):
		return StateDeleted
	case strings.ContainsAny(xy, "AC"), xy[0] == 'R':
		return StateAdded
	default:
		return StateModified
	}
}

func (c *Clones) branch(ctx context.Context, cl *clone) (string, error) {
	out, err := c.mirror.git.Run(ctx, cl.dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return "", fmt.Errorf("current branch: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// checkedOut returns the HEAD commit when branch is checked out in cl.
func (c *Clones) checkedOut(ctx context.Context, cl *clone, branch string) (string, error) {
	if err := ValidateBranch(ctx, c.mirror.git, branch); err != nil {
		return "", err
	}
	cur, err := c.branch(ctx, cl)
	if err != nil {
		return "", err
	}
	if cur != branch {
		return "", ErrNotCheckedOut
	}
	out, err := c.mirror.git.Run(ctx, cl.dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve HEAD: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// read returns path from the working tree. Requiring a regular file in HEAD
// rules out symlinked parents; os.Root keeps access inside the clone anyway.
func (c *Clones) read(ctx context.Context, cl *clone, branch, path string) (File, error) {
	git := c.mirror.git
	out, err := git.Run(ctx, cl.dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return File{}, fmt.Errorf("resolve HEAD: %w", err)
	}
	commit := strings.TrimSpace(string(out))
	if _, err := lookupFile(ctx, git, cl.dir, commit, path); err != nil {
		return File{}, err
	}
	root, err := os.OpenRoot(cl.dir)
	if err != nil {
		return File{}, fmt.Errorf("open clone: %w", err)
	}
	defer root.Close()
	info, err := root.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return File{}, ErrFileNotFound
	case err != nil:
		return File{}, fmt.Errorf("read file: %w", err)
	case !info.Mode().IsRegular():
		return File{}, fmt.Errorf("%w: not a regular file", ErrUnsupportedFile)
	}
	if err := checkSize(int(info.Size())); err != nil {
		return File{}, err
	}
	content, err := root.ReadFile(path)
	if err != nil {
		return File{}, fmt.Errorf("read file: %w", err)
	}
	if err := checkUTF8(content); err != nil {
		return File{}, err
	}
	// --no-filters: the hash of the bytes on disk, the same id git gives the
	// blob when the file is committed as is.
	blob, err := git.Run(ctx, cl.dir, "hash-object", "--no-filters", "--", path)
	if err != nil {
		return File{}, fmt.Errorf("hash file: %w", err)
	}
	return File{Branch: branch, Commit: commit, Path: path, Blob: strings.TrimSpace(string(blob)), Content: string(content)}, nil
}

func writeAtomic(dir, path string, content []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open clone: %w", err)
	}
	defer root.Close()
	info, err := root.Lstat(path)
	if err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	tmp := filepath.Join(filepath.Dir(path), ".specide-"+rand.Text()+".tmp")
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	_, err = f.Write(content)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = root.Rename(tmp, path)
	}
	if err != nil {
		_ = root.Remove(tmp)
		return fmt.Errorf("write file: %w", err)
	}
	return nil
}
