package httpapi_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/apiclient"
	"github.com/egor-bondarev/specide/internal/store"
	"github.com/egor-bondarev/specide/internal/testutil"
)

func branchNames(t *testing.T, c *apiclient.ClientWithResponses) []string {
	t.Helper()
	r, err := c.ListBranchesWithResponse(context.Background())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, r.StatusCode())
	var names []string
	for _, b := range r.JSON200.Branches {
		names = append(names, b.Name)
	}
	return names
}

func TestCreateBranch_MovesDraftToNewBranchSeenOnlyByItsEditor(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("feature", "feature", map[string]string{"b.md": "# B\n"})
	api := testutil.NewAPI(t, remote)
	editor := api.SignIn(t, store.Editor)
	saved := saveFile(t, editor, "README.md", "draft\n", getFile(t, editor, "main", "README.md").Blob)

	r, err := editor.CreateBranchWithResponse(context.Background(), apiclient.CreateBranchJSONRequestBody{Name: "anna/limits"})

	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, r.StatusCode(), string(r.Body))
	require.Equal(t, apiclient.Status{Branch: "anna/limits", Files: []apiclient.ChangedFile{
		{Path: "README.md", State: apiclient.Modified, Blob: &saved.JSON200.Blob},
	}}, *r.JSON201)
	require.Equal(t, "draft\n", getFile(t, editor, "anna/limits", "README.md").Content)
	require.Equal(t, []string{"anna/limits", "feature", "main"}, branchNames(t, editor))
	require.Equal(t, []string{"feature", "main"}, branchNames(t, api.Client), "a viewer sees pushed branches only")
}

func TestSwitchBranch_EditorWorksOnRemoteBranch(t *testing.T) {
	remote := testutil.NewRemote(t)
	api := testutil.NewAPI(t, remote)
	editor := api.SignIn(t, store.Editor)
	getFile(t, editor, "main", "README.md")
	remote.Commit("feature", "feature", map[string]string{"b.md": "# B\n"})
	api.Sync(t)

	r, err := editor.SwitchBranchWithResponse(context.Background(), apiclient.SwitchBranchJSONRequestBody{Name: "feature"})

	require.NoError(t, err)
	require.Equal(t, http.StatusOK, r.StatusCode(), string(r.Body))
	upstream := "origin/feature"
	require.Equal(t, apiclient.Status{Branch: "feature", Upstream: &upstream, Files: []apiclient.ChangedFile{}}, *r.JSON200)
	b := getFile(t, editor, "feature", "b.md")
	require.Equal(t, http.StatusOK, saveFile(t, editor, "b.md", "# B\n\nDraft.\n", b.Blob).StatusCode(), "the branch is editable now")
	require.Equal(t, "# Specs\n", getFile(t, editor, "main", "README.md").Content, "main is read from the mirror")
}

func TestSwitchBranch_ConflictReturnsFiles(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("feature", "feature", map[string]string{"README.md": "# Feature\n"})
	api := testutil.NewAPI(t, remote)
	editor := api.SignIn(t, store.Editor)
	saveFile(t, editor, "README.md", "draft\n", getFile(t, editor, "main", "README.md").Blob)

	r, err := editor.SwitchBranchWithResponse(context.Background(), apiclient.SwitchBranchJSONRequestBody{Name: "feature"})

	require.NoError(t, err)
	require.Equal(t, http.StatusConflict, r.StatusCode(), string(r.Body))
	require.Equal(t, apiclient.SWITCHCONFLICT, r.JSON409.Code)
	require.Equal(t, &[]string{"README.md"}, r.JSON409.Files)
	require.Equal(t, "main", status(t, editor).Branch)
}

func TestBranchOperations_Errors(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("feature", "feature", map[string]string{"b.md": "# B\n"})
	api := testutil.NewAPI(t, remote)
	editor := api.SignIn(t, store.Editor)

	tests := []struct {
		name   string
		call   func() (int, []byte, error)
		status int
		code   apiclient.ErrorCode
	}{
		{"create invalid name", createBranch(editor, "bad..name"), http.StatusBadRequest, apiclient.INVALIDBRANCH},
		{"create existing remote branch", createBranch(editor, "feature"), http.StatusConflict, apiclient.BRANCHEXISTS},
		{"switch to unknown branch", switchBranch(editor, "missing"), http.StatusNotFound, apiclient.BRANCHNOTFOUND},
		{"switch invalid name", switchBranch(editor, "-f"), http.StatusBadRequest, apiclient.INVALIDBRANCH},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body, err := tt.call()

			require.NoError(t, err)
			require.Equal(t, tt.status, code, string(body))
			require.Contains(t, string(body), string(tt.code))
		})
	}
	require.Equal(t, "main", status(t, editor).Branch)
}

func createBranch(c *apiclient.ClientWithResponses, name string) func() (int, []byte, error) {
	return func() (int, []byte, error) {
		r, err := c.CreateBranchWithResponse(context.Background(), apiclient.CreateBranchJSONRequestBody{Name: name})
		if err != nil {
			return 0, nil, err
		}
		return r.StatusCode(), r.Body, nil
	}
}

func switchBranch(c *apiclient.ClientWithResponses, name string) func() (int, []byte, error) {
	return func() (int, []byte, error) {
		r, err := c.SwitchBranchWithResponse(context.Background(), apiclient.SwitchBranchJSONRequestBody{Name: name})
		if err != nil {
			return 0, nil, err
		}
		return r.StatusCode(), r.Body, nil
	}
}
