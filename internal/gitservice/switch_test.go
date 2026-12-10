package gitservice_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/testutil"
)

// newSwitchClones is newClones that also returns the mirror, to sync it in
// a test, and the directory of alice's clone.
func newSwitchClones(t *testing.T) (*gitservice.Clones, *gitservice.Mirror, *testutil.Remote, string) {
	t.Helper()
	remote := testutil.NewRemote(t)
	remote.Commit("main", "add spec", map[string]string{"specs/a.md": "# A\n"})
	mirror := testutil.NewMirror(t, remote)
	root := filepath.Join(t.TempDir(), "users")
	return gitservice.NewClones(mirror, root, remote.Dir), mirror, remote, filepath.Join(root, "1", "repo")
}

func TestSwitchBranch_RemoteBranchPushedAfterCloneTracksOriginAndKeepsEdits(t *testing.T) {
	clones, mirror, remote, dir := newSwitchClones(t)
	blob := edit(t, clones, "specs/a.md", "draft\n")
	remote.Commit("feature", "feature", map[string]string{"b.md": "# B\n"})
	require.NoError(t, mirror.Sync(context.Background()))

	st, err := clones.SwitchBranch(context.Background(), alice, "feature")

	require.NoError(t, err)
	require.Equal(t, gitservice.Status{Branch: "feature", Upstream: "origin/feature", Files: []gitservice.ChangedFile{
		{Path: "specs/a.md", State: gitservice.StateModified, Blob: blob},
	}}, st)
	require.Equal(t, "origin/feature", testutil.Git(t, dir, "rev-parse", "--abbrev-ref", "feature@{upstream}"))
	require.Equal(t, remote.Dir, testutil.Git(t, dir, "remote", "get-url", "origin"), "origin still points at the remote")
	f, err := clones.ReadFile(context.Background(), alice, "feature", "b.md")
	require.NoError(t, err)
	require.Equal(t, "# B\n", f.Content)
}

func TestSwitchBranch_BackToLocalBranch(t *testing.T) {
	clones, mirror, remote, _ := newSwitchClones(t)
	remote.Commit("feature", "feature", map[string]string{"b.md": "# B\n"})
	require.NoError(t, mirror.Sync(context.Background()))
	_, err := clones.SwitchBranch(context.Background(), alice, "feature")
	require.NoError(t, err)

	st, err := clones.SwitchBranch(context.Background(), alice, "main")

	require.NoError(t, err)
	require.Equal(t, "main", st.Branch)
	require.Equal(t, "# A\n", read(t, clones, alice, "specs/a.md").Content)
}

func TestSwitchBranch_ConflictListsFilesAndChangesNothing(t *testing.T) {
	clones, mirror, remote, dir := newSwitchClones(t)
	remote.Commit("feature", "feature", map[string]string{"specs/a.md": "# A on feature\n", "README.md": "# Feature\n"})
	require.NoError(t, mirror.Sync(context.Background()))
	edit(t, clones, "specs/a.md", "draft a\n")
	edit(t, clones, "README.md", "draft readme\n")

	_, err := clones.SwitchBranch(context.Background(), alice, "feature")

	var conflict *gitservice.ConflictError
	require.ErrorAs(t, err, &conflict)
	require.ErrorIs(t, err, gitservice.ErrSwitchConflict)
	require.ElementsMatch(t, []string{"README.md", "specs/a.md"}, conflict.Files)
	require.Equal(t, "main", testutil.Git(t, dir, "branch", "--show-current"))
	require.Equal(t, "draft a\n", read(t, clones, alice, "specs/a.md").Content, "the draft is not lost")
}

func TestSwitchBranch_Errors(t *testing.T) {
	clones, _, _, _ := newSwitchClones(t)

	_, notFound := clones.SwitchBranch(context.Background(), alice, "missing")
	_, invalid := clones.SwitchBranch(context.Background(), alice, "bad..name")

	require.ErrorIs(t, notFound, gitservice.ErrBranchNotFound)
	require.ErrorIs(t, invalid, gitservice.ErrInvalidBranch)
}

func TestCreateBranch_StartsAtHeadWithoutUpstreamAndKeepsEdits(t *testing.T) {
	clones, _, _, dir := newSwitchClones(t)
	blob := edit(t, clones, "specs/a.md", "draft\n")
	head := testutil.Git(t, dir, "rev-parse", "HEAD")

	st, err := clones.CreateBranch(context.Background(), alice, "anna/limits")

	require.NoError(t, err)
	require.Equal(t, gitservice.Status{Branch: "anna/limits", Files: []gitservice.ChangedFile{
		{Path: "specs/a.md", State: gitservice.StateModified, Blob: blob},
	}}, st)
	require.Equal(t, head, testutil.Git(t, dir, "rev-parse", "anna/limits"))
	require.Empty(t, testutil.Git(t, dir, "for-each-ref", "--format=%(upstream)", "refs/heads/anna/limits"), "no upstream before the first push")
	branches, err := clones.Branches(context.Background(), alice)
	require.NoError(t, err)
	require.Equal(t, []gitservice.Branch{{Name: "anna/limits", Commit: head}, {Name: "main", Commit: head}}, branches)
}

func TestCreateBranch_Errors(t *testing.T) {
	clones, mirror, remote, _ := newSwitchClones(t)
	remote.Commit("on-remote", "x", map[string]string{"x.md": "x"})
	require.NoError(t, mirror.Sync(context.Background()))
	_, err := clones.CreateBranch(context.Background(), alice, "mine")
	require.NoError(t, err)

	tests := []struct {
		name, branch string
		want         error
	}{
		{"already in the clone", "main", gitservice.ErrBranchExists},
		{"created earlier", "mine", gitservice.ErrBranchExists},
		{"only on the remote", "on-remote", gitservice.ErrBranchExists},
		{"invalid name", "has space", gitservice.ErrInvalidBranch},
		{"option-like name", "-f", gitservice.ErrInvalidBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := clones.CreateBranch(context.Background(), alice, tt.branch)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
