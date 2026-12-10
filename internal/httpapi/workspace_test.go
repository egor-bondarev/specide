package httpapi_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/apiclient"
	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/store"
	"github.com/egor-bondarev/specide/internal/testutil"
)

func getFile(t *testing.T, c *apiclient.ClientWithResponses, branch, path string) *apiclient.FileContent {
	t.Helper()
	r, err := c.GetFileWithResponse(context.Background(), &apiclient.GetFileParams{Branch: branch, Path: path})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, r.StatusCode(), string(r.Body))
	return r.JSON200
}

func saveFile(t *testing.T, c *apiclient.ClientWithResponses, path, content, baseBlob string) *apiclient.SaveFileResponse {
	t.Helper()
	r, err := c.SaveFileWithResponse(context.Background(), &apiclient.SaveFileParams{Path: path},
		apiclient.SaveFileJSONRequestBody{Content: content, BaseBlob: baseBlob})
	require.NoError(t, err)
	return r
}

func TestSaveFile_EditorSeesDraftViewerSeesPushedVersion(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("main", "spec", map[string]string{"specs/limits.md": "# Limits\n"})
	api := testutil.NewAPI(t, remote)
	editor := api.SignIn(t, store.Editor)
	base := getFile(t, editor, "main", "specs/limits.md")

	saved := saveFile(t, editor, "specs/limits.md", "# Limits\n\nDraft.\n", base.Blob)

	require.Equal(t, http.StatusOK, saved.StatusCode(), string(saved.Body))
	require.Equal(t, "# Limits\n\nDraft.\n", saved.JSON200.Content)
	require.Equal(t, *saved.JSON200, *getFile(t, editor, "main", "specs/limits.md"))
	require.Equal(t, "# Limits\n", getFile(t, api.Client, "main", "specs/limits.md").Content)
	require.Equal(t, "# Limits\n", getFile(t, api.SignIn(t, store.Editor), "main", "specs/limits.md").Content,
		"another editor has a clone of their own")
}

func TestSaveFile_OldVersionIsRefusedWithConflict(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))
	editor := api.SignIn(t, store.Editor)
	base := getFile(t, editor, "main", "README.md")
	require.Equal(t, http.StatusOK, saveFile(t, editor, "README.md", "first tab\n", base.Blob).StatusCode())

	r := saveFile(t, editor, "README.md", "second tab\n", base.Blob)

	require.Equal(t, http.StatusConflict, r.StatusCode())
	require.Equal(t, apiclient.FILECHANGED, r.JSON409.Code)
	require.Equal(t, "first tab\n", getFile(t, editor, "main", "README.md").Content)
}

func TestSaveFile_Errors(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))
	editor := api.SignIn(t, store.Editor)
	blob := getFile(t, editor, "main", "README.md").Blob

	tests := []struct {
		name   string
		path   string
		status int
		code   apiclient.ErrorCode
	}{
		{"path traversal", "../etc/passwd.md", http.StatusBadRequest, apiclient.INVALIDPATH},
		{"not markdown", "notes.txt", http.StatusBadRequest, apiclient.UNSUPPORTEDFILE},
		{"missing file", "missing.md", http.StatusNotFound, apiclient.FILENOTFOUND},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := saveFile(t, editor, tt.path, "x", blob)

			require.Equal(t, tt.status, r.StatusCode(), string(r.Body))
			require.Contains(t, string(r.Body), string(tt.code))
		})
	}
}

func TestSaveFile_BodyOverLimitIsRejectedBeforeReadingIt(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))
	editor := api.SignIn(t, store.Editor)
	body := bytes.NewReader([]byte(`{"baseBlob":"x","content":"` + strings.Repeat("x", 4*gitservice.MaxFileSize) + `"}`))

	r, err := editor.SaveFileWithBodyWithResponse(context.Background(), &apiclient.SaveFileParams{Path: "README.md"}, "application/json", body)

	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, r.StatusCode())
	require.Equal(t, apiclient.INVALIDREQUEST, r.JSON400.Code)
}

func TestRestoreFile_DiscardsDraft(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))
	editor := api.SignIn(t, store.Editor)
	base := getFile(t, editor, "main", "README.md")
	require.Equal(t, http.StatusOK, saveFile(t, editor, "README.md", "draft\n", base.Blob).StatusCode())

	r, err := editor.RestoreFileWithResponse(context.Background(), &apiclient.RestoreFileParams{Path: "README.md"})

	require.NoError(t, err)
	require.Equal(t, http.StatusOK, r.StatusCode())
	require.Equal(t, *base, *r.JSON200)
	st, err := editor.GetStatusWithResponse(context.Background())
	require.NoError(t, err)
	require.Empty(t, st.JSON200.Files)
}

func TestGetStatus_ListsSavedFiles(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))
	editor := api.SignIn(t, store.Editor)
	base := getFile(t, editor, "main", "README.md")
	saved := saveFile(t, editor, "README.md", "draft\n", base.Blob)
	require.Equal(t, http.StatusOK, saved.StatusCode())

	r, err := editor.GetStatusWithResponse(context.Background())

	require.NoError(t, err)
	upstream := "origin/main"
	require.Equal(t, apiclient.Status{
		Branch:   "main",
		Upstream: &upstream,
		Files:    []apiclient.ChangedFile{{Path: "README.md", State: apiclient.Modified, Blob: &saved.JSON200.Blob}},
	}, *r.JSON200)
}

func TestGetFile_EditorReadsOtherBranchesFromMirror(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("feature", "feature", map[string]string{"b.md": "# B\n"})
	api := testutil.NewAPI(t, remote)
	editor := api.SignIn(t, store.Editor)

	f := getFile(t, editor, "feature", "b.md")
	files, err := editor.ListFilesWithResponse(context.Background(), &apiclient.ListFilesParams{Branch: "feature"})

	require.NoError(t, err)
	require.Equal(t, "# B\n", f.Content)
	require.Equal(t, http.StatusOK, files.StatusCode())
	require.Equal(t, []apiclient.FileEntry{{Path: "README.md"}, {Path: "b.md"}}, files.JSON200.Files)
}

func getCommitted(t *testing.T, c *apiclient.ClientWithResponses, path string) *apiclient.GetFileResponse {
	t.Helper()
	head := apiclient.HEAD
	r, err := c.GetFileWithResponse(context.Background(), &apiclient.GetFileParams{Branch: "main", Path: path, Ref: &head})
	require.NoError(t, err)
	return r
}

func status(t *testing.T, c *apiclient.ClientWithResponses) apiclient.Status {
	t.Helper()
	r, err := c.GetStatusWithResponse(context.Background())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, r.StatusCode())
	return *r.JSON200
}

func commit(t *testing.T, c *apiclient.ClientWithResponses, message string, files ...apiclient.CommitFile) *apiclient.CommitResponse {
	t.Helper()
	r, err := c.CommitWithResponse(context.Background(), apiclient.CommitJSONRequestBody{Message: message, Files: files})
	require.NoError(t, err)
	return r
}

func TestGetFile_RefHEADIsTheBaseOfTheDiff(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))
	editor := api.SignIn(t, store.Editor)
	saveFile(t, editor, "README.md", "draft\n", getFile(t, editor, "main", "README.md").Blob)

	r := getCommitted(t, editor, "README.md")

	require.Equal(t, http.StatusOK, r.StatusCode())
	require.Equal(t, "# Specs\n", r.JSON200.Content)
	require.Equal(t, "draft\n", getFile(t, editor, "main", "README.md").Content)
}

func TestGetFile_UnknownRefIsRejected(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))
	ref := apiclient.GetFileParamsRef("main~1")

	r, err := api.Client.GetFileWithResponse(context.Background(), &apiclient.GetFileParams{Branch: "main", Path: "README.md", Ref: &ref})

	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, r.StatusCode())
	require.Equal(t, apiclient.INVALIDREQUEST, r.JSON400.Code)
}

func TestCommit_CommitsSelectedFilesOnlyInTheEditorsClone(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("main", "spec", map[string]string{"specs/limits.md": "# Limits\n"})
	api := testutil.NewAPI(t, remote)
	editor := api.SignIn(t, store.Editor)
	saveFile(t, editor, "specs/limits.md", "# Limits\n\nDaily.\n", getFile(t, editor, "main", "specs/limits.md").Blob)
	saveFile(t, editor, "README.md", "not ready\n", getFile(t, editor, "main", "README.md").Blob)
	limits := status(t, editor).Files[1]
	require.Equal(t, "specs/limits.md", limits.Path)

	r := commit(t, editor, "Add daily limit", apiclient.CommitFile{Path: limits.Path, Blob: *limits.Blob})

	require.Equal(t, http.StatusOK, r.StatusCode(), string(r.Body))
	require.Equal(t, "# Limits\n\nDaily.\n", getCommitted(t, editor, "specs/limits.md").JSON200.Content)
	require.Equal(t, r.JSON200.Commit, getFile(t, editor, "main", "specs/limits.md").Commit)
	require.Equal(t, []apiclient.ChangedFile{{Path: "README.md", State: apiclient.Modified, Blob: status(t, editor).Files[0].Blob}}, status(t, editor).Files)
	require.Equal(t, "# Limits\n", getFile(t, api.Client, "main", "specs/limits.md").Content, "nothing is pushed yet")
}

func TestCommit_Errors(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))
	editor := api.SignIn(t, store.Editor)
	base := getFile(t, editor, "main", "README.md")
	saveFile(t, editor, "README.md", "draft\n", base.Blob)
	blob := *status(t, editor).Files[0].Blob

	tests := []struct {
		name    string
		message string
		files   []apiclient.CommitFile
		status  int
		code    apiclient.ErrorCode
	}{
		{"empty message", "  ", []apiclient.CommitFile{{Path: "README.md", Blob: blob}}, http.StatusBadRequest, apiclient.INVALIDCOMMIT},
		{"no files", "msg", []apiclient.CommitFile{}, http.StatusBadRequest, apiclient.INVALIDCOMMIT},
		{"path traversal", "msg", []apiclient.CommitFile{{Path: "../x.md", Blob: blob}}, http.StatusBadRequest, apiclient.INVALIDPATH},
		{"version the user did not see", "msg", []apiclient.CommitFile{{Path: "README.md", Blob: base.Blob}}, http.StatusConflict, apiclient.FILECHANGED},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := commit(t, editor, tt.message, tt.files...)

			require.Equal(t, tt.status, r.StatusCode(), string(r.Body))
			require.Contains(t, string(r.Body), string(tt.code))
		})
	}
	require.Len(t, status(t, editor).Files, 1, "nothing was committed")
}
