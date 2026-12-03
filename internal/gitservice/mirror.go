package gitservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egor-bondarev/specide/internal/pathguard"
)

// MaxFileSize limits the size of a file served by ReadFile.
const MaxFileSize = 5 << 20

var (
	ErrBranchNotFound  = errors.New("branch not found")
	ErrFileNotFound    = errors.New("file not found")
	ErrUnsupportedFile = errors.New("unsupported file")
)

// Branch is a branch of the remote repository.
type Branch struct {
	Name   string
	Commit string
}

// BranchList is the set of remote branches and the remote default branch.
type BranchList struct {
	Default  string
	Branches []Branch
}

// Tree lists markdown files of a branch at a commit.
type Tree struct {
	Branch string
	Commit string
	Files  []string
}

// File is the content of a file at a branch tip.
type File struct {
	Branch  string
	Commit  string
	Path    string
	Blob    string
	Content string
}

// Mirror is a bare mirror of the remote repository. It serves read-only
// views of pushed branches; nobody writes to it except Sync.
type Mirror struct {
	dir    string
	git    Runner
	syncMu sync.Mutex
}

// OpenMirror opens the mirror in dir, cloning remoteURL into it when dir does
// not exist yet.
func OpenMirror(ctx context.Context, git Runner, dir, remoteURL string) (*Mirror, error) {
	m := &Mirror{dir: dir, git: git}
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			return nil, fmt.Errorf("create mirror parent: %w", err)
		}
		if _, err := git.Run(ctx, "", "clone", "--mirror", "--end-of-options", remoteURL, dir); err != nil {
			return nil, fmt.Errorf("clone mirror: %w", err)
		}
		return m, nil
	} else if err != nil {
		return nil, fmt.Errorf("stat mirror: %w", err)
	}
	out, err := git.Run(ctx, dir, "rev-parse", "--is-bare-repository")
	if err != nil {
		return nil, fmt.Errorf("open mirror: %w", err)
	}
	if strings.TrimSpace(string(out)) != "true" {
		return nil, fmt.Errorf("open mirror: %s is not a bare repository", dir)
	}
	return m, nil
}

// Sync fetches the remote and prunes branches deleted there.
func (m *Mirror) Sync(ctx context.Context) error {
	m.syncMu.Lock()
	defer m.syncMu.Unlock()
	if _, err := m.git.Run(ctx, m.dir, "fetch", "--prune", "origin"); err != nil {
		return fmt.Errorf("sync mirror: %w", err)
	}
	return nil
}

// Branches lists branches of the remote, sorted by name.
func (m *Mirror) Branches(ctx context.Context) (BranchList, error) {
	out, err := m.git.Run(ctx, m.dir, "for-each-ref", "--sort=refname", "--format=%(refname:strip=2)%00%(objectname)", "refs/heads/")
	if err != nil {
		return BranchList{}, fmt.Errorf("list branches: %w", err)
	}
	var list BranchList
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		name, commit, ok := strings.Cut(line, "\x00")
		if !ok {
			return BranchList{}, fmt.Errorf("list branches: unexpected line %q", line)
		}
		list.Branches = append(list.Branches, Branch{Name: name, Commit: commit})
	}
	head, err := m.git.Run(ctx, m.dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err == nil {
		list.Default = strings.TrimSpace(string(head))
	}
	return list, nil
}

// ListFiles lists markdown files of branch, sorted by path. Symlinks and
// paths that pathguard rejects are left out.
func (m *Mirror) ListFiles(ctx context.Context, branch string) (Tree, error) {
	commit, err := m.resolve(ctx, branch)
	if err != nil {
		return Tree{}, err
	}
	files, err := listMarkdown(ctx, m.git, m.dir, commit)
	if err != nil {
		return Tree{}, err
	}
	return Tree{Branch: branch, Commit: commit, Files: files}, nil
}

// ReadFile returns the content of a markdown file at the tip of branch.
func (m *Mirror) ReadFile(ctx context.Context, branch, path string) (File, error) {
	if err := checkMarkdownPath(path); err != nil {
		return File{}, err
	}
	commit, err := m.resolve(ctx, branch)
	if err != nil {
		return File{}, err
	}
	return readCommitted(ctx, m.git, m.dir, commit, branch, path)
}

// readCommitted reads a markdown file as committed in commit.
func readCommitted(ctx context.Context, git Runner, dir, commit, branch, path string) (File, error) {
	e, err := lookupFile(ctx, git, dir, commit, path)
	if err != nil {
		return File{}, err
	}
	sizeOut, err := git.Run(ctx, dir, "cat-file", "-s", e.sha)
	if err != nil {
		return File{}, fmt.Errorf("read file size: %w", err)
	}
	size, err := strconv.Atoi(strings.TrimSpace(string(sizeOut)))
	if err != nil {
		return File{}, fmt.Errorf("read file size: %w", err)
	}
	if err := checkSize(size); err != nil {
		return File{}, err
	}
	content, err := git.Run(ctx, dir, "cat-file", "blob", e.sha)
	if err != nil {
		return File{}, fmt.Errorf("read file: %w", err)
	}
	if err := checkUTF8(content); err != nil {
		return File{}, err
	}
	return File{Branch: branch, Commit: commit, Path: path, Blob: e.sha, Content: string(content)}, nil
}

// resolve returns the commit at the tip of branch.
func (m *Mirror) resolve(ctx context.Context, branch string) (string, error) {
	if err := ValidateBranch(ctx, m.git, branch); err != nil {
		return "", err
	}
	out, err := m.git.Run(ctx, m.dir, "rev-parse", "--verify", "--quiet", "--end-of-options", "refs/heads/"+branch+"^{commit}")
	if err != nil {
		if exitCode(err) == 1 {
			return "", ErrBranchNotFound
		}
		return "", fmt.Errorf("resolve branch: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

type treeEntry struct {
	mode, typ, sha, path string
}

func (e treeEntry) isRegularFile() bool {
	return e.typ == "blob" && (e.mode == "100644" || e.mode == "100755")
}

// parseTreeEntry parses one record of `git ls-tree -z`:
// "<mode> SP <type> SP <sha> TAB <path>".
func parseTreeEntry(rec []byte) (treeEntry, error) {
	meta, path, ok := strings.Cut(string(rec), "\t")
	if !ok {
		return treeEntry{}, fmt.Errorf("ls-tree: unexpected record %q", rec)
	}
	fields := strings.Fields(meta)
	if len(fields) != 3 {
		return treeEntry{}, fmt.Errorf("ls-tree: unexpected record %q", rec)
	}
	return treeEntry{mode: fields[0], typ: fields[1], sha: fields[2], path: path}, nil
}

// listMarkdown lists markdown files of commit in the repository at dir,
// sorted by path. Symlinks and paths that pathguard rejects are left out.
func listMarkdown(ctx context.Context, git Runner, dir, commit string) ([]string, error) {
	out, err := git.Run(ctx, dir, "ls-tree", "-r", "-z", "--full-tree", commit)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	files := []string{}
	for _, rec := range bytes.Split(out, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		e, err := parseTreeEntry(rec)
		if err != nil {
			return nil, err
		}
		if e.isRegularFile() && pathguard.IsMarkdown(e.path) && pathguard.Check(e.path) == nil {
			files = append(files, e.path)
		}
	}
	return files, nil
}

// lookupFile finds path in commit and checks it is a regular file.
func lookupFile(ctx context.Context, git Runner, dir, commit, path string) (treeEntry, error) {
	out, err := git.Run(ctx, dir, "ls-tree", "-z", "--full-tree", commit, "--", path)
	if err != nil {
		return treeEntry{}, fmt.Errorf("read file: %w", err)
	}
	rec, _, _ := bytes.Cut(out, []byte{0})
	if len(rec) == 0 {
		return treeEntry{}, ErrFileNotFound
	}
	e, err := parseTreeEntry(rec)
	if err != nil {
		return treeEntry{}, err
	}
	switch {
	case e.typ == "tree":
		return treeEntry{}, ErrFileNotFound
	case !e.isRegularFile():
		return treeEntry{}, fmt.Errorf("%w: not a regular file", ErrUnsupportedFile)
	}
	return e, nil
}

func checkMarkdownPath(path string) error {
	if err := pathguard.Check(path); err != nil {
		return err
	}
	if !pathguard.IsMarkdown(path) {
		return fmt.Errorf("%w: only .md files are supported", ErrUnsupportedFile)
	}
	return nil
}

func checkSize(size int) error {
	if size > MaxFileSize {
		return fmt.Errorf("%w: file is larger than %d bytes", ErrUnsupportedFile, MaxFileSize)
	}
	return nil
}

func checkUTF8(content []byte) error {
	if !utf8.Valid(content) {
		return fmt.Errorf("%w: file is not valid UTF-8", ErrUnsupportedFile)
	}
	return nil
}
