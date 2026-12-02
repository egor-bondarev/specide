// Package testutil holds helpers that let tests read like scenarios:
// create a remote repository, commit to it as a colleague would, start the
// API against it.
package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egor-bondarev/specide/internal/gitservice"
)

// isolatedEnv makes git ignore the global and system configuration of the
// machine running the tests: no user hooks, no signing, no surprises.
var isolatedEnv = []string{
	"GIT_CONFIG_GLOBAL=" + os.DevNull,
	"GIT_CONFIG_NOSYSTEM=1",
	"GIT_AUTHOR_NAME=Test Colleague",
	"GIT_AUTHOR_EMAIL=colleague@example.com",
	"GIT_COMMITTER_NAME=Test Colleague",
	"GIT_COMMITTER_EMAIL=colleague@example.com",
}

// Runner returns the production git runner with the test isolation applied.
func Runner() gitservice.Runner {
	r := gitservice.NewRunner("")
	r.Env = append(r.Env, isolatedEnv...)
	return r
}

// Git runs git in dir and fails the test on error. It returns trimmed stdout.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), isolatedEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Remote is a bare repository playing the part of GitHub or GitLab, plus a
// private working clone used to push commits to it as a colleague would.
type Remote struct {
	t    testing.TB
	Dir  string
	work string
}

// NewRemote creates a bare remote whose default branch is main with one
// commit containing README.md.
func NewRemote(t testing.TB) *Remote {
	t.Helper()
	root := t.TempDir()
	r := &Remote{t: t, Dir: filepath.Join(root, "remote.git"), work: filepath.Join(root, "colleague")}
	Git(t, root, "init", "--bare", "--initial-branch=main", r.Dir)
	Git(t, root, "init", "--initial-branch=main", r.work)
	Git(t, r.work, "remote", "add", "origin", r.Dir)
	r.Commit("main", "initial commit", map[string]string{"README.md": "# Specs\n"})
	return r
}

// Commit writes files on branch and pushes the commit to the remote. The
// branch is created from main when it does not exist yet. It returns the SHA
// of the new commit.
func (r *Remote) Commit(branch, message string, files map[string]string) string {
	r.t.Helper()
	r.checkout(branch)
	for p, content := range files {
		full := filepath.Join(r.work, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	return r.commitAndPush(branch, message)
}

// Symlink commits a symbolic link at path pointing to target.
func (r *Remote) Symlink(branch, path, target string) {
	r.t.Helper()
	r.checkout(branch)
	full := filepath.Join(r.work, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Symlink(target, full); err != nil {
		r.t.Fatal(err)
	}
	r.commitAndPush(branch, "add symlink "+path)
}

// DeleteBranch deletes branch on the remote.
func (r *Remote) DeleteBranch(branch string) {
	r.t.Helper()
	Git(r.t, r.work, "push", "origin", "--delete", branch)
}

func (r *Remote) checkout(branch string) {
	r.t.Helper()
	if Git(r.t, r.work, "branch", "--list", branch) != "" {
		Git(r.t, r.work, "switch", "--quiet", branch)
		return
	}
	if Git(r.t, r.work, "branch", "--list", "main") == "" {
		Git(r.t, r.work, "switch", "--quiet", "--orphan", branch)
		return
	}
	Git(r.t, r.work, "switch", "--quiet", "-c", branch, "main")
}

func (r *Remote) commitAndPush(branch, message string) string {
	r.t.Helper()
	Git(r.t, r.work, "add", "--all")
	Git(r.t, r.work, "commit", "--quiet", "-m", message)
	Git(r.t, r.work, "push", "--quiet", "origin", branch)
	return Git(r.t, r.work, "rev-parse", "HEAD")
}
