package gitservice_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/testutil"
)

var boris = gitservice.Author{Name: "Борис", Email: "boris@example.com"}

// commitAs saves content to path in the clone of user and commits it.
func commitAs(t *testing.T, c *gitservice.Clones, user int64, author gitservice.Author, path, content string) {
	t.Helper()
	ctx := context.Background()
	st, err := c.Status(ctx, user)
	require.NoError(t, err)
	f, err := c.ReadFile(ctx, user, st.Branch, path)
	require.NoError(t, err)
	saved, err := c.WriteFile(ctx, user, path, content, f.Blob)
	require.NoError(t, err)
	_, err = c.Commit(ctx, user, author, "Change "+path, []gitservice.CommitFile{{Path: path, Blob: saved.Blob}})
	require.NoError(t, err)
}

func TestPush_SendsCommitsAndViewersSeeThemInMirror(t *testing.T) {
	clones, mirror, remote, dir := newSwitchClones(t)
	commitAs(t, clones, alice, anna, "specs/a.md", "# A\n\nPushed.\n")
	before, err := clones.Status(context.Background(), alice)
	require.NoError(t, err)
	require.Equal(t, 1, before.Ahead)

	st, err := clones.Push(context.Background(), alice)

	require.NoError(t, err)
	require.Equal(t, gitservice.Status{Branch: "main", Upstream: "origin/main", Files: []gitservice.ChangedFile{}}, st)
	require.Equal(t, testutil.Git(t, dir, "rev-parse", "HEAD"), testutil.Git(t, remote.Dir, "rev-parse", "main"))
	f, err := mirror.ReadFile(context.Background(), "main", "specs/a.md")
	require.NoError(t, err)
	require.Equal(t, "# A\n\nPushed.\n", f.Content)
}

func TestPushPull_TwoEditorsOnOneBranch(t *testing.T) {
	ctx := context.Background()
	clones, _, remote, _ := newSwitchClones(t)
	commitAs(t, clones, alice, anna, "specs/a.md", "# A\n\nAnna.\n")
	commitAs(t, clones, bob, boris, "README.md", "# Specs\n\nBoris.\n")
	_, err := clones.Push(ctx, alice)
	require.NoError(t, err)

	_, err = clones.Push(ctx, bob)
	require.ErrorIs(t, err, gitservice.ErrPushRejected)

	fetched, err := clones.Fetch(ctx, bob)
	require.NoError(t, err)
	require.Equal(t, [2]int{1, 1}, [2]int{fetched.Ahead, fetched.Behind}, "one to push, one to pull")

	pulled, err := clones.Pull(ctx, bob)
	require.NoError(t, err)
	require.Equal(t, [2]int{1, 0}, [2]int{pulled.Ahead, pulled.Behind})
	require.Equal(t, "# A\n\nAnna.\n", read(t, clones, bob, "specs/a.md").Content)

	_, err = clones.Push(ctx, bob)
	require.NoError(t, err)
	require.Equal(t, "0", testutil.Git(t, remote.Dir, "rev-list", "--merges", "--count", "main"), "history stays linear")
	require.Equal(t, "Борис <boris@example.com>|Spec IDE <specide@localhost>",
		testutil.Git(t, remote.Dir, "log", "-1", "--format=%an <%ae>|%cn <%ce>", "main"), "a rebased commit keeps its author")
}

func TestPull_ConflictIsUndoneAndListsFiles(t *testing.T) {
	ctx := context.Background()
	clones, _, _, _ := newSwitchClones(t)
	commitAs(t, clones, alice, anna, "specs/a.md", "# A\n\nAnna.\n")
	commitAs(t, clones, bob, boris, "specs/a.md", "# A\n\nBoris.\n")
	_, err := clones.Push(ctx, alice)
	require.NoError(t, err)
	head := commitOf(t, clones, bob)

	_, err = clones.Pull(ctx, bob)

	var conflict *gitservice.PullConflictError
	require.ErrorAs(t, err, &conflict)
	require.ErrorIs(t, err, gitservice.ErrPullConflict)
	require.Equal(t, []string{"specs/a.md"}, conflict.Files)
	require.Equal(t, head, commitOf(t, clones, bob), "the clone is back where it was")
	require.Equal(t, "# A\n\nBoris.\n", read(t, clones, bob, "specs/a.md").Content)
	st, err := clones.Status(ctx, bob)
	require.NoError(t, err)
	require.Empty(t, st.Files)
	require.Equal(t, [2]int{1, 1}, [2]int{st.Ahead, st.Behind})
}

func commitOf(t *testing.T, c *gitservice.Clones, user int64) string {
	t.Helper()
	return read(t, c, user, "specs/a.md").Commit
}

func TestPull_RefusesUncommittedChanges(t *testing.T) {
	clones, _, _, _ := newSwitchClones(t)
	edit(t, clones, "specs/a.md", "draft\n")

	_, err := clones.Pull(context.Background(), alice)

	require.ErrorIs(t, err, gitservice.ErrUncommittedChanges)
	require.Equal(t, "draft\n", read(t, clones, alice, "specs/a.md").Content)
}

func TestPull_BringsRemoteCommitsWithoutLocalOnes(t *testing.T) {
	clones, _, remote, _ := newSwitchClones(t)
	read(t, clones, alice, "specs/a.md")
	remote.Commit("main", "colleague", map[string]string{"specs/a.md": "# A\n\nColleague.\n"})

	st, err := clones.Pull(context.Background(), alice)

	require.NoError(t, err)
	require.Equal(t, [2]int{0, 0}, [2]int{st.Ahead, st.Behind})
	require.Equal(t, "# A\n\nColleague.\n", read(t, clones, alice, "specs/a.md").Content)
}

func TestPush_RemoteRefusalIsDeniedWithItsReason(t *testing.T) {
	clones, _, remote, _ := newSwitchClones(t)
	commitAs(t, clones, alice, anna, "specs/a.md", "# A\n\nPushed.\n")
	hook := filepath.Join(remote.Dir, "hooks", "pre-receive")
	require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\necho 'main is protected' >&2\nexit 1\n"), 0o755))

	_, err := clones.Push(context.Background(), alice)

	require.ErrorIs(t, err, gitservice.ErrPushDenied)
	require.ErrorContains(t, err, "main is protected")
}

func TestPush_NewBranchGetsUpstreamAndReachesMirror(t *testing.T) {
	ctx := context.Background()
	clones, mirror, _, _ := newSwitchClones(t)
	_, err := clones.CreateBranch(ctx, alice, "anna/limits")
	require.NoError(t, err)
	commitAs(t, clones, alice, anna, "specs/a.md", "# A\n\nLimits.\n")
	before, err := clones.Status(ctx, alice)
	require.NoError(t, err)
	require.Equal(t, "", before.Upstream)
	require.Equal(t, 1, before.Ahead, "a never pushed branch counts commits no remote branch has")
	nothing, err := clones.Pull(ctx, alice)
	require.NoError(t, err, "a branch without upstream has nothing to pull")
	require.Equal(t, before, nothing)

	st, err := clones.Push(ctx, alice)

	require.NoError(t, err)
	require.Equal(t, "origin/anna/limits", st.Upstream)
	require.Equal(t, 0, st.Ahead)
	f, err := mirror.ReadFile(ctx, "anna/limits", "specs/a.md")
	require.NoError(t, err)
	require.Equal(t, "# A\n\nLimits.\n", f.Content)
}

func TestFetch_UnreachableRemoteIsReported(t *testing.T) {
	clones, _, remote, _ := newSwitchClones(t)
	read(t, clones, alice, "specs/a.md")
	require.NoError(t, os.RemoveAll(remote.Dir))

	_, fetchErr := clones.Fetch(context.Background(), alice)
	_, pushErr := clones.Push(context.Background(), alice)

	require.ErrorIs(t, fetchErr, gitservice.ErrRemoteUnavailable)
	require.ErrorIs(t, pushErr, gitservice.ErrRemoteUnavailable)
}
