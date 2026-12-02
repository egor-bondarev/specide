package gitservice_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/pathguard"
	"github.com/egor-bondarev/specide/internal/testutil"
)

func TestOpenMirror_ClonesRemoteOnFirstStart(t *testing.T) {
	remote := testutil.NewRemote(t)
	dir := filepath.Join(t.TempDir(), "data", "mirror.git")

	_, err := gitservice.OpenMirror(context.Background(), testutil.Runner(), dir, remote.Dir)

	require.NoError(t, err)
	require.Equal(t, "true", testutil.Git(t, dir, "rev-parse", "--is-bare-repository"))
}

func TestOpenMirror_ReopensExistingMirror(t *testing.T) {
	remote := testutil.NewRemote(t)
	dir := filepath.Join(t.TempDir(), "mirror.git")
	_, err := gitservice.OpenMirror(context.Background(), testutil.Runner(), dir, remote.Dir)
	require.NoError(t, err)

	_, err = gitservice.OpenMirror(context.Background(), testutil.Runner(), dir, remote.Dir)

	require.NoError(t, err)
}

func TestOpenMirror_RefusesNonBareDirectory(t *testing.T) {
	remote := testutil.NewRemote(t)
	dir := t.TempDir()
	testutil.Git(t, dir, "init", "--quiet")

	_, err := gitservice.OpenMirror(context.Background(), testutil.Runner(), dir, remote.Dir)

	require.ErrorContains(t, err, "not a bare repository")
}

func TestOpenMirror_FailsForUnreachableRemote(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mirror.git")

	_, err := gitservice.OpenMirror(context.Background(), testutil.Runner(), dir, filepath.Join(t.TempDir(), "missing.git"))

	require.Error(t, err)
	require.NoDirExists(t, dir)
}

func TestBranches_ListsRemoteBranchesAndDefault(t *testing.T) {
	remote := testutil.NewRemote(t)
	featureTip := remote.Commit("feature/payments-limits", "add limits", map[string]string{"specs/limits.md": "# Limits\n"})
	mainTip := testutil.Git(t, remote.Dir, "rev-parse", "main")
	mirror := testutil.NewMirror(t, remote)

	list, err := mirror.Branches(context.Background())

	require.NoError(t, err)
	require.Equal(t, "main", list.Default)
	require.Equal(t, []gitservice.Branch{
		{Name: "feature/payments-limits", Commit: featureTip},
		{Name: "main", Commit: mainTip},
	}, list.Branches)
}

func TestSync_PicksUpNewAndDeletedBranches(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("old", "old branch", map[string]string{"a.md": "a"})
	mirror := testutil.NewMirror(t, remote)

	remote.DeleteBranch("old")
	newTip := remote.Commit("fix/typo", "fix typo", map[string]string{"b.md": "b"})
	require.NoError(t, mirror.Sync(context.Background()))

	list, err := mirror.Branches(context.Background())
	require.NoError(t, err)
	names := make([]string, 0, len(list.Branches))
	for _, b := range list.Branches {
		names = append(names, b.Name)
	}
	require.Equal(t, []string{"fix/typo", "main"}, names)
	require.Equal(t, newTip, list.Branches[0].Commit)
}

func TestListFiles_ReturnsOnlyMarkdownSortedByPath(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("main", "add specs", map[string]string{
		"specs/payments/limits.md":   "# Limits\n",
		"specs/payments/errors.md":   "# Errors\n",
		"specs/onboarding/roles.md":  "# Roles\n",
		"specs/payments/diagram.png": "not markdown",
		"Makefile":                   "all:\n",
	})
	remote.Symlink("main", "specs/link.md", "payments/limits.md")
	tip := testutil.Git(t, remote.Dir, "rev-parse", "main")
	mirror := testutil.NewMirror(t, remote)

	tree, err := mirror.ListFiles(context.Background(), "main")

	require.NoError(t, err)
	require.Equal(t, tip, tree.Commit)
	require.Equal(t, []string{
		"README.md",
		"specs/onboarding/roles.md",
		"specs/payments/errors.md",
		"specs/payments/limits.md",
	}, tree.Files)
}

func TestListFiles_DiffersBetweenBranches(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("feature/x", "draft", map[string]string{"specs/draft.md": "# Draft\n"})
	mirror := testutil.NewMirror(t, remote)

	mainTree, err := mirror.ListFiles(context.Background(), "main")
	require.NoError(t, err)
	featureTree, err := mirror.ListFiles(context.Background(), "feature/x")
	require.NoError(t, err)

	require.Equal(t, []string{"README.md"}, mainTree.Files)
	require.Equal(t, []string{"README.md", "specs/draft.md"}, featureTree.Files)
}

func TestListFiles_Errors(t *testing.T) {
	mirror := testutil.NewMirror(t, testutil.NewRemote(t))

	_, err := mirror.ListFiles(context.Background(), "missing")
	require.ErrorIs(t, err, gitservice.ErrBranchNotFound)

	_, err = mirror.ListFiles(context.Background(), "--all")
	require.ErrorIs(t, err, gitservice.ErrInvalidBranch)
}

func TestReadFile_ReturnsContentAndBlob(t *testing.T) {
	remote := testutil.NewRemote(t)
	content := "---\ntitle: Лимиты\n---\n# Лимиты платежей\n\n- **5 000 ₽**\n"
	tip := remote.Commit("main", "add limits", map[string]string{"specs/payments/limits.md": content})
	mirror := testutil.NewMirror(t, remote)

	f, err := mirror.ReadFile(context.Background(), "main", "specs/payments/limits.md")

	require.NoError(t, err)
	require.Equal(t, content, f.Content, "content must be returned byte for byte, frontmatter included")
	require.Equal(t, tip, f.Commit)
	require.Equal(t, testutil.Git(t, remote.Dir, "rev-parse", "main:specs/payments/limits.md"), f.Blob)
}

func TestReadFile_ReadsBranchTip(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("main", "v1", map[string]string{"a.md": "v1"})
	remote.Commit("feature/x", "v2", map[string]string{"a.md": "v2"})
	mirror := testutil.NewMirror(t, remote)

	onMain, err := mirror.ReadFile(context.Background(), "main", "a.md")
	require.NoError(t, err)
	onFeature, err := mirror.ReadFile(context.Background(), "feature/x", "a.md")
	require.NoError(t, err)

	require.Equal(t, "v1", onMain.Content)
	require.Equal(t, "v2", onFeature.Content)
}

func TestReadFile_Errors(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("main", "files", map[string]string{
		"specs/a.md":      "a",
		"specs/image.png": "png",
		"specs/bin.md":    "\xff\xfe binary",
	})
	remote.Symlink("main", "specs/link.md", "a.md")
	mirror := testutil.NewMirror(t, remote)

	tests := []struct {
		name    string
		branch  string
		path    string
		wantErr error
	}{
		{"missing file", "main", "specs/missing.md", gitservice.ErrFileNotFound},
		{"directory", "main", "specs", gitservice.ErrUnsupportedFile},
		{"not markdown", "main", "specs/image.png", gitservice.ErrUnsupportedFile},
		{"symlink", "main", "specs/link.md", gitservice.ErrUnsupportedFile},
		{"not utf-8", "main", "specs/bin.md", gitservice.ErrUnsupportedFile},
		{"traversal", "main", "../outside.md", pathguard.ErrInvalid},
		{"git internals", "main", ".git/config.md", pathguard.ErrInvalid},
		{"missing branch", "nope", "specs/a.md", gitservice.ErrBranchNotFound},
		{"invalid branch", "a..b", "specs/a.md", gitservice.ErrInvalidBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := mirror.ReadFile(context.Background(), tt.branch, tt.path)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestReadFile_DirectoryWithMarkdownExtensionIsNotFound(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("main", "folder", map[string]string{"notes.md/inner.md": "inner"})
	mirror := testutil.NewMirror(t, remote)

	_, err := mirror.ReadFile(context.Background(), "main", "notes.md")

	require.ErrorIs(t, err, gitservice.ErrFileNotFound)
}

func TestReadFile_RejectsTooLargeFile(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("main", "big", map[string]string{"big.md": strings.Repeat("a", gitservice.MaxFileSize+1)})
	mirror := testutil.NewMirror(t, remote)

	_, err := mirror.ReadFile(context.Background(), "main", "big.md")

	require.ErrorIs(t, err, gitservice.ErrUnsupportedFile)
}

func TestReadFile_DoesNotTouchServerFiles(t *testing.T) {
	// A path that would escape the repository must be rejected before git runs,
	// even if such a file exists next to the mirror.
	remote := testutil.NewRemote(t)
	mirror := testutil.NewMirror(t, remote)
	secret := filepath.Join(filepath.Dir(remote.Dir), "secret.md")
	require.NoError(t, os.WriteFile(secret, []byte("secret"), 0o600))

	_, err := mirror.ReadFile(context.Background(), "main", "../secret.md")

	require.ErrorIs(t, err, pathguard.ErrInvalid)
}
