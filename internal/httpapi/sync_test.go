package httpapi_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/apiclient"
	"github.com/egor-bondarev/specide/internal/store"
	"github.com/egor-bondarev/specide/internal/testutil"
)

// commitFile saves content to path on main and commits it.
func commitFile(t *testing.T, c *apiclient.ClientWithResponses, path, content string) {
	t.Helper()
	saved := saveFile(t, c, path, content, getFile(t, c, "main", path).Blob)
	require.Equal(t, http.StatusOK, saved.StatusCode(), string(saved.Body))
	r := commit(t, c, "Change "+path, apiclient.CommitFile{Path: path, Blob: saved.JSON200.Blob})
	require.Equal(t, http.StatusOK, r.StatusCode(), string(r.Body))
}

func TestPushPull_TwoEditorsOnOneBranch(t *testing.T) {
	ctx := context.Background()
	remote := testutil.NewRemote(t)
	remote.Commit("main", "spec", map[string]string{"specs/a.md": "# A\n"})
	api := testutil.NewAPI(t, remote)
	anna, boris := api.SignIn(t, store.Editor), api.SignIn(t, store.Editor)
	commitFile(t, anna, "specs/a.md", "# A\n\nAnna.\n")
	commitFile(t, boris, "README.md", "# Specs\n\nBoris.\n")

	pushed, err := anna.PushWithResponse(ctx)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, pushed.StatusCode(), string(pushed.Body))
	require.Equal(t, 0, pushed.JSON200.Ahead)
	require.Equal(t, "# A\n\nAnna.\n", getFile(t, api.Client, "main", "specs/a.md").Content, "a viewer sees the push")

	rejected, err := boris.PushWithResponse(ctx)
	require.NoError(t, err)
	require.Equal(t, http.StatusConflict, rejected.StatusCode())
	require.Equal(t, apiclient.PUSHREJECTED, rejected.JSON409.Code)

	fetched, err := boris.FetchRemoteWithResponse(ctx)
	require.NoError(t, err)
	require.Equal(t, [2]int{1, 1}, [2]int{fetched.JSON200.Ahead, fetched.JSON200.Behind})

	pulled, err := boris.PullWithResponse(ctx)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, pulled.StatusCode(), string(pulled.Body))
	require.Equal(t, [2]int{1, 0}, [2]int{pulled.JSON200.Ahead, pulled.JSON200.Behind})

	again, err := boris.PushWithResponse(ctx)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, again.StatusCode(), string(again.Body))
	require.Equal(t, "# Specs\n\nBoris.\n", getFile(t, api.Client, "main", "README.md").Content)
	require.Equal(t, "# A\n\nAnna.\n", getFile(t, api.Client, "main", "specs/a.md").Content)
}

func TestPull_ConflictAndDirtyTreeAreRefused(t *testing.T) {
	ctx := context.Background()
	api := testutil.NewAPI(t, testutil.NewRemote(t))
	anna, boris := api.SignIn(t, store.Editor), api.SignIn(t, store.Editor)
	commitFile(t, anna, "README.md", "# Anna\n")
	commitFile(t, boris, "README.md", "# Boris\n")
	pushed, err := anna.PushWithResponse(ctx)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, pushed.StatusCode())

	conflict, err := boris.PullWithResponse(ctx)

	require.NoError(t, err)
	require.Equal(t, http.StatusConflict, conflict.StatusCode(), string(conflict.Body))
	require.Equal(t, apiclient.PULLCONFLICT, conflict.JSON409.Code)
	require.Equal(t, &[]string{"README.md"}, conflict.JSON409.Files)
	require.Equal(t, "# Boris\n", getFile(t, boris, "main", "README.md").Content)

	saveFile(t, boris, "README.md", "draft\n", getFile(t, boris, "main", "README.md").Blob)
	dirty, err := boris.PullWithResponse(ctx)

	require.NoError(t, err)
	require.Equal(t, http.StatusConflict, dirty.StatusCode())
	require.Equal(t, apiclient.UNCOMMITTEDCHANGES, dirty.JSON409.Code)
}

func TestSync_UnreachableRemoteIsBadGatewayWithoutDetails(t *testing.T) {
	remote := testutil.NewRemote(t)
	api := testutil.NewAPI(t, remote)
	editor := api.SignIn(t, store.Editor)
	getFile(t, editor, "main", "README.md")
	require.NoError(t, os.RemoveAll(remote.Dir))

	r, err := editor.FetchRemoteWithResponse(context.Background())

	require.NoError(t, err)
	require.Equal(t, http.StatusBadGateway, r.StatusCode())
	require.Equal(t, apiclient.REMOTEUNAVAILABLE, r.JSON502.Code)
	require.NotContains(t, string(r.Body), remote.Dir, "the remote address stays in the log")
}
