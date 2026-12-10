package httpapi_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/apiclient"
	"github.com/egor-bondarev/specide/internal/testutil"
)

// These tests talk to a real HTTP server over a real git mirror through the
// client generated from api/openapi.yaml, so they also check that responses
// match the contract.

func TestListBranches(t *testing.T) {
	remote := testutil.NewRemote(t)
	featureTip := remote.Commit("feature/payments-limits", "limits", map[string]string{"specs/limits.md": "# Limits\n"})
	api := testutil.NewAPI(t, remote)

	resp, err := api.Client.ListBranchesWithResponse(context.Background())

	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode())
	require.Equal(t, "main", resp.JSON200.DefaultBranch)
	require.Len(t, resp.JSON200.Branches, 2)
	require.Equal(t, apiclient.Branch{Name: "feature/payments-limits", Commit: featureTip}, resp.JSON200.Branches[0])
	require.Equal(t, "main", resp.JSON200.Branches[1].Name)
}

func TestListBranches_ShowsBranchPushedAfterStartOnlyAfterSync(t *testing.T) {
	remote := testutil.NewRemote(t)
	api := testutil.NewAPI(t, remote)
	remote.Commit("fix/typo", "typo", map[string]string{"a.md": "a"})

	before, err := api.Client.ListBranchesWithResponse(context.Background())
	require.NoError(t, err)
	require.Len(t, before.JSON200.Branches, 1, "the mirror serves the last fetched state")

	api.Sync(t)

	after, err := api.Client.ListBranchesWithResponse(context.Background())
	require.NoError(t, err)
	require.Len(t, after.JSON200.Branches, 2)
}

func TestListFiles(t *testing.T) {
	remote := testutil.NewRemote(t)
	tip := remote.Commit("main", "specs", map[string]string{
		"specs/payments/limits.md": "# Limits\n",
		"specs/payments/logo.png":  "png",
	})
	api := testutil.NewAPI(t, remote)

	resp, err := api.Client.ListFilesWithResponse(context.Background(), &apiclient.ListFilesParams{Branch: "main"})

	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode())
	require.Equal(t, apiclient.FileList{
		Branch: "main",
		Commit: tip,
		Files:  []apiclient.FileEntry{{Path: "README.md"}, {Path: "specs/payments/limits.md"}},
	}, *resp.JSON200)
}

func TestGetFile(t *testing.T) {
	remote := testutil.NewRemote(t)
	content := "# Лимиты платежей\n\nЭндпоинт: `POST /payments`\n"
	tip := remote.Commit("feature/payments-limits", "limits", map[string]string{"specs/payments/limits.md": content})
	api := testutil.NewAPI(t, remote)

	resp, err := api.Client.GetFileWithResponse(context.Background(), &apiclient.GetFileParams{
		Branch: "feature/payments-limits",
		Path:   "specs/payments/limits.md",
	})

	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode())
	require.Equal(t, content, resp.JSON200.Content)
	require.Equal(t, tip, resp.JSON200.Commit)
	require.Equal(t, "specs/payments/limits.md", resp.JSON200.Path)
	require.NotEmpty(t, resp.JSON200.Blob)
}

func TestGetFile_Errors(t *testing.T) {
	remote := testutil.NewRemote(t)
	remote.Commit("main", "files", map[string]string{"specs/a.md": "a", "specs/logo.png": "png"})
	api := testutil.NewAPI(t, remote)

	tests := []struct {
		name       string
		branch     string
		path       string
		wantStatus int
		wantCode   apiclient.ErrorCode
	}{
		{"missing file", "main", "specs/missing.md", http.StatusNotFound, apiclient.FILENOTFOUND},
		{"missing branch", "nope", "specs/a.md", http.StatusNotFound, apiclient.BRANCHNOTFOUND},
		{"invalid branch", "--upload-pack=x", "specs/a.md", http.StatusBadRequest, apiclient.INVALIDBRANCH},
		{"path traversal", "main", "../../etc/passwd.md", http.StatusBadRequest, apiclient.INVALIDPATH},
		{"absolute path", "main", "/etc/passwd", http.StatusBadRequest, apiclient.INVALIDPATH},
		{"not markdown", "main", "specs/logo.png", http.StatusBadRequest, apiclient.UNSUPPORTEDFILE},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := api.Client.GetFileWithResponse(context.Background(), &apiclient.GetFileParams{Branch: tt.branch, Path: tt.path})

			require.NoError(t, err)
			require.Equal(t, tt.wantStatus, resp.StatusCode())
			apiErr := resp.JSON400
			if tt.wantStatus == http.StatusNotFound {
				apiErr = resp.JSON404
			}
			require.NotNil(t, apiErr, "error body must be JSON: %s", resp.Body)
			require.Equal(t, tt.wantCode, apiErr.Code)
		})
	}
}

func TestMissingRequiredParameterReturnsJSONError(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))

	for _, url := range []string{"/api/files", "/api/file?branch=main", "/api/file?path=a.md"} {
		t.Run(url, func(t *testing.T) {
			resp, err := api.HTTP.Get(api.URL + url)
			require.NoError(t, err)
			defer resp.Body.Close()

			parsed, err := apiclient.ParseGetFileResponse(resp)
			require.NoError(t, err)
			require.Equal(t, http.StatusBadRequest, parsed.StatusCode())
			require.NotNil(t, parsed.JSON400)
			require.Equal(t, apiclient.INVALIDREQUEST, parsed.JSON400.Code)
		})
	}
}

func TestUnknownRouteIsNotFound(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))

	resp, err := api.HTTP.Get(api.URL + "/api/nope")

	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestWrongMethodIsRejected(t *testing.T) {
	api := testutil.NewAPI(t, testutil.NewRemote(t))

	req, err := http.NewRequest(http.MethodDelete, api.URL+"/api/branches", nil)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := api.HTTP.Do(req)

	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
}
