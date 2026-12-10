package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/api"
	"github.com/egor-bondarev/specide/internal/apiclient"
	"github.com/egor-bondarev/specide/internal/auth"
	"github.com/egor-bondarev/specide/internal/httpapi"
	"github.com/egor-bondarev/specide/internal/store"
	"github.com/egor-bondarev/specide/internal/testutil"
)

type caller = func(t *testing.T, a *testutil.API, c *apiclient.ClientWithResponses) int

// calls makes one valid request per operation of api/openapi.yaml.
var calls = map[string]caller{
	"login": func(t *testing.T, a *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.LoginWithResponse(context.Background(), apiclient.LoginJSONRequestBody{Login: a.AddUser(t, store.Viewer), Password: testutil.Password})
		require.NoError(t, err)
		return r.StatusCode()
	},
	"logout": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.LogoutWithResponse(context.Background())
		require.NoError(t, err)
		return r.StatusCode()
	},
	"getMe": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.GetMeWithResponse(context.Background())
		require.NoError(t, err)
		return r.StatusCode()
	},
	"listBranches": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.ListBranchesWithResponse(context.Background())
		require.NoError(t, err)
		return r.StatusCode()
	},
	"listFiles": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.ListFilesWithResponse(context.Background(), &apiclient.ListFilesParams{Branch: "main"})
		require.NoError(t, err)
		return r.StatusCode()
	},
	"getFile": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.GetFileWithResponse(context.Background(), &apiclient.GetFileParams{Branch: "main", Path: "README.md"})
		require.NoError(t, err)
		return r.StatusCode()
	},
	"saveFile": func(t *testing.T, a *testutil.API, c *apiclient.ClientWithResponses) int {
		blob := testutil.Git(t, a.Remote.Dir, "rev-parse", "main:README.md")
		r, err := c.SaveFileWithResponse(context.Background(), &apiclient.SaveFileParams{Path: "README.md"},
			apiclient.SaveFileJSONRequestBody{Content: "# Specs\n", BaseBlob: blob})
		require.NoError(t, err)
		return r.StatusCode()
	},
	"restoreFile": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.RestoreFileWithResponse(context.Background(), &apiclient.RestoreFileParams{Path: "README.md"})
		require.NoError(t, err)
		return r.StatusCode()
	},
	"commit": func(t *testing.T, a *testutil.API, c *apiclient.ClientWithResponses) int {
		blob := testutil.Git(t, a.Remote.Dir, "rev-parse", "main:README.md")
		saved, err := c.SaveFileWithResponse(context.Background(), &apiclient.SaveFileParams{Path: "README.md"},
			apiclient.SaveFileJSONRequestBody{Content: "# Changed\n", BaseBlob: blob})
		require.NoError(t, err)
		if saved.JSON200 != nil {
			blob = saved.JSON200.Blob
		}
		r, err := c.CommitWithResponse(context.Background(), apiclient.CommitJSONRequestBody{
			Message: "Change readme", Files: []apiclient.CommitFile{{Path: "README.md", Blob: blob}},
		})
		require.NoError(t, err)
		return r.StatusCode()
	},
	"getStatus": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.GetStatusWithResponse(context.Background())
		require.NoError(t, err)
		return r.StatusCode()
	},
	"createBranch": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.CreateBranchWithResponse(context.Background(), apiclient.CreateBranchJSONRequestBody{Name: "matrix"})
		require.NoError(t, err)
		return r.StatusCode()
	},
	"fetchRemote": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.FetchRemoteWithResponse(context.Background())
		require.NoError(t, err)
		return r.StatusCode()
	},
	"push": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.PushWithResponse(context.Background())
		require.NoError(t, err)
		return r.StatusCode()
	},
	"pull": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.PullWithResponse(context.Background())
		require.NoError(t, err)
		return r.StatusCode()
	},
	"switchBranch": func(t *testing.T, _ *testutil.API, c *apiclient.ClientWithResponses) int {
		r, err := c.SwitchBranchWithResponse(context.Background(), apiclient.SwitchBranchJSONRequestBody{Name: "main"})
		require.NoError(t, err)
		return r.StatusCode()
	},
}

// matrix is the role × operation table from ADR 0005, section API.
var matrix = []struct {
	op                        string
	anonymous, viewer, editor int
}{
	{"login", 200, 200, 200},
	{"logout", 401, 204, 204},
	{"getMe", 401, 200, 200},
	{"listBranches", 401, 200, 200},
	{"listFiles", 401, 200, 200},
	{"getFile", 401, 200, 200},
	{"saveFile", 401, 403, 200},
	{"restoreFile", 401, 403, 200},
	{"getStatus", 401, 403, 200},
	{"commit", 401, 403, 200},
	{"createBranch", 401, 403, 201},
	{"switchBranch", 401, 403, 200},
	{"fetchRemote", 401, 403, 200},
	{"push", 401, 403, 200},
	{"pull", 401, 403, 200},
}

func TestAuthorizationMatrix(t *testing.T) {
	a := testutil.NewAPI(t, testutil.NewRemote(t))

	for _, row := range matrix {
		for _, who := range []struct {
			name string
			want int
			c    func(t *testing.T) *apiclient.ClientWithResponses
		}{
			{"anonymous", row.anonymous, func(t *testing.T) *apiclient.ClientWithResponses { return a.Anonymous(t) }},
			{"viewer", row.viewer, func(t *testing.T) *apiclient.ClientWithResponses { return a.SignIn(t, store.Viewer) }},
			{"editor", row.editor, func(t *testing.T) *apiclient.ClientWithResponses { return a.SignIn(t, store.Editor) }},
		} {
			t.Run(row.op+"/"+who.name, func(t *testing.T) {
				t.Parallel()
				require.Equal(t, who.want, calls[row.op](t, a, who.c(t)))
			})
		}
	}
}

// A new operation in the contract fails this test until it gets a row in the matrix.
func TestAuthorizationMatrix_CoversEveryOperation(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData(api.Spec)
	require.NoError(t, err)
	var inSpec, inMatrix []string
	for _, item := range doc.Paths.Map() {
		for _, op := range item.Operations() {
			inSpec = append(inSpec, op.OperationID)
		}
	}
	for _, row := range matrix {
		inMatrix = append(inMatrix, row.op)
		require.Contains(t, calls, row.op)
	}
	sort.Strings(inSpec)
	sort.Strings(inMatrix)
	require.Equal(t, inSpec, inMatrix)
}

func TestLogin_SetsHardenedSessionCookie(t *testing.T) {
	for _, secure := range []bool{false, true} {
		t.Run(map[bool]string{false: "http", true: "https"}[secure], func(t *testing.T) {
			s := testutil.NewStore(t)
			hash, err := auth.HashPassword("pass-word-1")
			require.NoError(t, err)
			_, err = s.CreateUser(context.Background(), store.User{Login: "anna", Name: "Анна", Email: "anna@example.com", Role: store.Editor, PasswordHash: hash})
			require.NoError(t, err)
			srv := httptest.NewServer(httpapi.NewHandler(nil, nil, s, slog.New(slog.NewTextHandler(io.Discard, nil)), secure))
			defer srv.Close()

			resp, err := http.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"login":"Anna","password":"pass-word-1"}`))
			require.NoError(t, err)
			defer resp.Body.Close()
			parsed, err := apiclient.ParseLoginResponse(resp)
			require.NoError(t, err)

			require.Equal(t, http.StatusOK, parsed.StatusCode(), "login is case-insensitive")
			require.Equal(t, apiclient.User{Login: "anna", Name: "Анна", Email: "anna@example.com", Role: apiclient.Editor}, *parsed.JSON200)
			cookies := resp.Cookies()
			require.Len(t, cookies, 1)
			c := cookies[0]
			require.Equal(t, "specide_session", c.Name)
			require.NotEmpty(t, c.Value)
			require.True(t, c.HttpOnly)
			require.Equal(t, http.SameSiteLaxMode, c.SameSite)
			require.Equal(t, "/", c.Path)
			require.Equal(t, 30*24*3600, c.MaxAge)
			require.Equal(t, secure, c.Secure)
		})
	}
}

func TestLogin_WrongPasswordAndUnknownLoginLookTheSame(t *testing.T) {
	a := testutil.NewAPI(t, testutil.NewRemote(t))
	login := a.AddUser(t, store.Editor)

	var bodies []string
	for _, creds := range []apiclient.LoginRequest{
		{Login: login, Password: "wrong-password"},
		{Login: "nobody", Password: testutil.Password},
		{Login: login, Password: ""},
	} {
		r, err := a.Anonymous(t).LoginWithResponse(context.Background(), creds)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, r.StatusCode())
		require.Empty(t, r.HTTPResponse.Header.Values("Set-Cookie"))
		bodies = append(bodies, string(r.Body))
	}
	require.Equal(t, bodies[0], bodies[1])
	require.Equal(t, bodies[0], bodies[2])
	require.Contains(t, bodies[0], string(apiclient.INVALIDCREDENTIALS))
}

func TestLogin_MalformedBody(t *testing.T) {
	a := testutil.NewAPI(t, testutil.NewRemote(t))

	resp, err := http.Post(a.URL+"/api/login", "application/json", strings.NewReader(`{"login":`))
	require.NoError(t, err)
	defer resp.Body.Close()
	parsed, err := apiclient.ParseLoginResponse(resp)
	require.NoError(t, err)

	require.Equal(t, http.StatusBadRequest, parsed.StatusCode())
	require.Equal(t, apiclient.INVALIDREQUEST, parsed.JSON400.Code)
}

func TestGetMe_ReturnsTheSignedInUser(t *testing.T) {
	a := testutil.NewAPI(t, testutil.NewRemote(t))
	c := a.SignIn(t, store.Editor)

	r, err := c.GetMeWithResponse(context.Background())

	require.NoError(t, err)
	require.Equal(t, apiclient.Editor, r.JSON200.Role)
	require.True(t, strings.HasPrefix(r.JSON200.Login, "editor"))
}

func TestLogout_EndsSessionOnTheServer(t *testing.T) {
	a := testutil.NewAPI(t, testutil.NewRemote(t))
	login := a.AddUser(t, store.Editor)
	resp, err := http.Post(a.URL+"/api/login", "application/json",
		strings.NewReader(`{"login":"`+login+`","password":"`+testutil.Password+`"}`))
	require.NoError(t, err)
	resp.Body.Close()
	cookie := resp.Cookies()[0]

	send := func(method, path string) *http.Response {
		req, err := http.NewRequest(method, a.URL+path, nil)
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		return resp
	}

	require.Equal(t, http.StatusOK, send(http.MethodGet, "/api/me").StatusCode)
	out := send(http.MethodPost, "/api/logout")
	require.Equal(t, http.StatusNoContent, out.StatusCode)
	require.Less(t, out.Cookies()[0].MaxAge, 0, "browser drops the cookie")

	// A copy of the cookie kept elsewhere is dead too.
	require.Equal(t, http.StatusUnauthorized, send(http.MethodGet, "/api/me").StatusCode)
}

func TestSession_UnknownOrExpiredTokenIsRejected(t *testing.T) {
	a := testutil.NewAPI(t, testutil.NewRemote(t))
	u, err := a.Store.UserByLogin(context.Background(), a.AddUser(t, store.Editor))
	require.NoError(t, err)
	expired := auth.NewToken()
	require.NoError(t, a.Store.CreateSession(context.Background(), auth.HashToken(expired), u.ID, time.Now().Add(-time.Second)))

	for name, token := range map[string]string{"expired": expired, "unknown": auth.NewToken(), "empty": ""} {
		t.Run(name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, a.URL+"/api/me", nil)
			require.NoError(t, err)
			req.AddCookie(&http.Cookie{Name: "specide_session", Value: token})
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			defer resp.Body.Close()
			parsed, err := apiclient.ParseGetMeResponse(resp)
			require.NoError(t, err)

			require.Equal(t, http.StatusUnauthorized, parsed.StatusCode())
			require.Equal(t, apiclient.UNAUTHENTICATED, parsed.JSON401.Code)
		})
	}
}

// Writes accept only JSON: a cross-site HTML form cannot send it, so with
// SameSite=Lax this is the CSRF protection.
func TestWrites_RequireJSONContentType(t *testing.T) {
	a := testutil.NewAPI(t, testutil.NewRemote(t))

	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x", "application/jsonp"} {
		t.Run("login "+ct, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, a.URL+"/api/login", strings.NewReader(`{"login":"a","password":"b"}`))
			require.NoError(t, err)
			if ct != "" {
				req.Header.Set("Content-Type", ct)
			}
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			defer resp.Body.Close()
			parsed, err := apiclient.ParseLoginResponse(resp)
			require.NoError(t, err)

			require.Equal(t, http.StatusUnsupportedMediaType, parsed.StatusCode())
			require.Equal(t, apiclient.UNSUPPORTEDMEDIATYPE, parsed.JSON415.Code)
		})
	}

	t.Run("logout of a signed-in user", func(t *testing.T) {
		resp, err := a.HTTP.Post(a.URL+"/api/logout", "text/plain", nil)
		require.NoError(t, err)
		resp.Body.Close()
		require.Equal(t, http.StatusUnsupportedMediaType, resp.StatusCode)

		me, err := a.Client.GetMeWithResponse(context.Background())
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, me.StatusCode(), "the session survives")
	})

	t.Run("charset parameter is fine", func(t *testing.T) {
		resp, err := http.Post(a.URL+"/api/login", "application/json; charset=utf-8", strings.NewReader(`{"login":"nobody","password":"x"}`))
		require.NoError(t, err)
		resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})
}
