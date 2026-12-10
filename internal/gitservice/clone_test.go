package gitservice_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/pathguard"
	"github.com/egor-bondarev/specide/internal/testutil"
)

const (
	alice int64 = 1
	bob   int64 = 2
)

// newClones returns the clones of a remote whose main has specs/a.md, and
// the directory they live in.
func newClones(t *testing.T) (*gitservice.Clones, *testutil.Remote, string) {
	t.Helper()
	remote := testutil.NewRemote(t)
	remote.Commit("main", "add spec", map[string]string{"specs/a.md": "# A\n"})
	root := filepath.Join(t.TempDir(), "users")
	return gitservice.NewClones(testutil.NewMirror(t, remote), root, remote.Dir), remote, root
}

func read(t *testing.T, c *gitservice.Clones, user int64, path string) gitservice.File {
	t.Helper()
	f, err := c.ReadFile(context.Background(), user, "main", path)
	require.NoError(t, err)
	return f
}

func TestClones_CreatesCloneOnFirstUseWithOriginOnRemote(t *testing.T) {
	clones, remote, root := newClones(t)

	_, err := clones.Status(context.Background(), alice)

	require.NoError(t, err)
	dir := filepath.Join(root, "1", "repo")
	require.Equal(t, remote.Dir, testutil.Git(t, dir, "remote", "get-url", "origin"))
	require.NoDirExists(t, dir+".tmp")
}

func TestClones_ReplacesHalfMadeCloneLeftByCrash(t *testing.T) {
	clones, _, root := newClones(t)
	leftover := filepath.Join(root, "1", "repo.tmp")
	require.NoError(t, os.MkdirAll(leftover, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(leftover, "junk"), []byte("x"), 0o644))

	_, err := clones.Status(context.Background(), alice)

	require.NoError(t, err)
	require.NoDirExists(t, leftover)
}

func TestReadFile_UnchangedFileHasSameBlobAsInMirror(t *testing.T) {
	clones, remote, _ := newClones(t)
	want := testutil.Git(t, remote.Dir, "rev-parse", "main:specs/a.md")

	f := read(t, clones, alice, "specs/a.md")

	require.Equal(t, want, f.Blob)
	require.Equal(t, "# A\n", f.Content)
}

func TestWriteFile_SavesToWorkingTreeAndShowsInStatus(t *testing.T) {
	clones, _, _ := newClones(t)
	base := read(t, clones, alice, "specs/a.md")

	saved, err := clones.WriteFile(context.Background(), alice, "specs/a.md", "# A\n\nMore.\n", base.Blob)

	require.NoError(t, err)
	require.Equal(t, "# A\n\nMore.\n", saved.Content)
	require.NotEqual(t, base.Blob, saved.Blob)
	require.Equal(t, saved, read(t, clones, alice, "specs/a.md"))
	st, err := clones.Status(context.Background(), alice)
	require.NoError(t, err)
	require.Equal(t, gitservice.Status{
		Branch:   "main",
		Upstream: "origin/main",
		Files:    []gitservice.ChangedFile{{Path: "specs/a.md", State: gitservice.StateModified, Blob: saved.Blob}},
	}, st)
}

func TestWriteFile_RefusesEditBasedOnOldVersion(t *testing.T) {
	clones, _, _ := newClones(t)
	base := read(t, clones, alice, "specs/a.md")
	_, err := clones.WriteFile(context.Background(), alice, "specs/a.md", "first tab\n", base.Blob)
	require.NoError(t, err)

	_, err = clones.WriteFile(context.Background(), alice, "specs/a.md", "second tab\n", base.Blob)

	require.ErrorIs(t, err, gitservice.ErrFileChanged)
	require.Equal(t, "first tab\n", read(t, clones, alice, "specs/a.md").Content)
}

func TestWriteFile_ConcurrentSavesFromSameVersionLetOnlyOneThrough(t *testing.T) {
	clones, _, _ := newClones(t)
	base := read(t, clones, alice, "specs/a.md")

	const tabs = 8
	errs := make([]error, tabs)
	var wg sync.WaitGroup
	for i := range tabs {
		wg.Go(func() {
			_, errs[i] = clones.WriteFile(context.Background(), alice, "specs/a.md", strings.Repeat("x", i+1), base.Blob)
		})
	}
	wg.Wait()

	saved := 0
	for _, err := range errs {
		if err == nil {
			saved++
		} else {
			require.ErrorIs(t, err, gitservice.ErrFileChanged)
		}
	}
	require.Equal(t, 1, saved)
}

func TestWriteFile_UsersDoNotSeeEachOthersEdits(t *testing.T) {
	clones, _, _ := newClones(t)
	base := read(t, clones, alice, "specs/a.md")

	_, err := clones.WriteFile(context.Background(), alice, "specs/a.md", "alice's draft\n", base.Blob)

	require.NoError(t, err)
	require.Equal(t, "# A\n", read(t, clones, bob, "specs/a.md").Content)
}

func TestWriteFile_Errors(t *testing.T) {
	clones, _, _ := newClones(t)
	blob := read(t, clones, alice, "specs/a.md").Blob

	tests := []struct {
		name    string
		path    string
		content string
		want    error
	}{
		{"file not in branch", "specs/new.md", "x", gitservice.ErrFileNotFound},
		{"not markdown", "specs/a.txt", "x", gitservice.ErrUnsupportedFile},
		{"path outside repository", "../a.md", "x", pathguard.ErrInvalid},
		{"git internals", ".git/config.md", "x", pathguard.ErrInvalid},
		{"invalid UTF-8", "specs/a.md", "\xff", gitservice.ErrUnsupportedFile},
		{"too large", "specs/a.md", strings.Repeat("x", gitservice.MaxFileSize+1), gitservice.ErrUnsupportedFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := clones.WriteFile(context.Background(), alice, tt.path, tt.content, blob)

			require.ErrorIs(t, err, tt.want)
		})
	}
	require.Equal(t, "# A\n", read(t, clones, alice, "specs/a.md").Content)
}

func TestRestore_ReturnsFileToLastCommit(t *testing.T) {
	clones, _, _ := newClones(t)
	base := read(t, clones, alice, "specs/a.md")
	_, err := clones.WriteFile(context.Background(), alice, "specs/a.md", "draft\n", base.Blob)
	require.NoError(t, err)

	restored, err := clones.Restore(context.Background(), alice, "specs/a.md")

	require.NoError(t, err)
	require.Equal(t, base, restored)
	st, err := clones.Status(context.Background(), alice)
	require.NoError(t, err)
	require.Empty(t, st.Files)
}

func TestRestore_UnknownFileIsNotFound(t *testing.T) {
	clones, _, _ := newClones(t)

	_, err := clones.Restore(context.Background(), alice, "specs/missing.md")

	require.ErrorIs(t, err, gitservice.ErrFileNotFound)
}

func TestClones_OtherBranchesAreNotCheckedOut(t *testing.T) {
	clones, remote, _ := newClones(t)
	remote.Commit("feature", "feature", map[string]string{"b.md": "b"})

	_, listErr := clones.ListFiles(context.Background(), alice, "feature")
	_, readErr := clones.ReadFile(context.Background(), alice, "feature", "b.md")

	require.ErrorIs(t, listErr, gitservice.ErrNotCheckedOut)
	require.ErrorIs(t, readErr, gitservice.ErrNotCheckedOut)
}

var anna = gitservice.Author{Name: "Анна Петрова", Email: "anna@example.com"}

// edit saves content to path in alice's clone and returns the new blob.
func edit(t *testing.T, c *gitservice.Clones, path, content string) string {
	t.Helper()
	f, err := c.WriteFile(context.Background(), alice, path, content, read(t, c, alice, path).Blob)
	require.NoError(t, err)
	return f.Blob
}

func TestStatus_CarriesBlobOfFileOnDisk(t *testing.T) {
	clones, _, _ := newClones(t)
	blob := edit(t, clones, "specs/a.md", "draft\n")

	st, err := clones.Status(context.Background(), alice)

	require.NoError(t, err)
	require.Equal(t, []gitservice.ChangedFile{{Path: "specs/a.md", State: gitservice.StateModified, Blob: blob}}, st.Files)
}

func TestReadCommitted_ReturnsLastCommitNotTheDraft(t *testing.T) {
	clones, _, _ := newClones(t)
	edit(t, clones, "specs/a.md", "draft\n")

	f, err := clones.ReadCommitted(context.Background(), alice, "main", "specs/a.md")

	require.NoError(t, err)
	require.Equal(t, "# A\n", f.Content)
}

func TestCommit_CommitsOnlySelectedFilesAsTheUser(t *testing.T) {
	clones, _, root := newClones(t)
	blobA := edit(t, clones, "specs/a.md", "# A\n\nCommitted.\n")
	edit(t, clones, "README.md", "not ready\n")

	commit, err := clones.Commit(context.Background(), alice, anna, "  Describe limits  \n", []gitservice.CommitFile{{Path: "specs/a.md", Blob: blobA}})

	require.NoError(t, err)
	dir := filepath.Join(root, "1", "repo")
	require.Equal(t, commit, testutil.Git(t, dir, "rev-parse", "HEAD"))
	require.Equal(t, "Анна Петрова <anna@example.com>|Spec IDE <specide@localhost>|Describe limits",
		testutil.Git(t, dir, "log", "-1", "--format=%an <%ae>|%cn <%ce>|%B"))
	require.Equal(t, "specs/a.md", testutil.Git(t, dir, "show", "--name-only", "--format=", "HEAD"))
	require.Equal(t, "# A\n\nCommitted.", testutil.Git(t, dir, "show", "HEAD:specs/a.md"))
	st, err := clones.Status(context.Background(), alice)
	require.NoError(t, err)
	require.Equal(t, []string{"README.md"}, paths(st))
}

func TestCommit_FileChangedAfterUserSawItIsRefused(t *testing.T) {
	clones, _, root := newClones(t)
	seen := edit(t, clones, "specs/a.md", "what the user saw\n")
	edit(t, clones, "specs/a.md", "saved later in another tab\n")
	dir := filepath.Join(root, "1", "repo")
	head := testutil.Git(t, dir, "rev-parse", "HEAD")

	_, err := clones.Commit(context.Background(), alice, anna, "msg", []gitservice.CommitFile{{Path: "specs/a.md", Blob: seen}})

	require.ErrorIs(t, err, gitservice.ErrFileChanged)
	require.Equal(t, head, testutil.Git(t, dir, "rev-parse", "HEAD"))
	require.Empty(t, testutil.Git(t, dir, "diff", "--cached", "--name-only"), "the index stays empty")
}

func TestCommit_UnchangedFileIsRefused(t *testing.T) {
	clones, _, _ := newClones(t)
	blob := read(t, clones, alice, "specs/a.md").Blob

	_, err := clones.Commit(context.Background(), alice, anna, "msg", []gitservice.CommitFile{{Path: "specs/a.md", Blob: blob}})

	require.ErrorIs(t, err, gitservice.ErrFileChanged)
}

func TestCommit_InvalidRequests(t *testing.T) {
	clones, _, _ := newClones(t)
	blob := edit(t, clones, "specs/a.md", "draft\n")
	one := []gitservice.CommitFile{{Path: "specs/a.md", Blob: blob}}

	tests := []struct {
		name    string
		message string
		files   []gitservice.CommitFile
		want    error
	}{
		{"empty message", " \n ", one, gitservice.ErrInvalidCommit},
		{"message too long", strings.Repeat("x", gitservice.MaxCommitMessage+1), one, gitservice.ErrInvalidCommit},
		{"no files", "msg", nil, gitservice.ErrInvalidCommit},
		{"path outside repository", "msg", []gitservice.CommitFile{{Path: "../a.md", Blob: blob}}, pathguard.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := clones.Commit(context.Background(), alice, anna, tt.message, tt.files)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func paths(st gitservice.Status) []string {
	var out []string
	for _, f := range st.Files {
		out = append(out, f.Path)
	}
	return out
}
