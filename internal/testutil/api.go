package testutil

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/egor-bondarev/specide/internal/apiclient"
	"github.com/egor-bondarev/specide/internal/auth"
	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/httpapi"
	"github.com/egor-bondarev/specide/internal/store"
)

// Password is the password of every user created by API.AddUser.
const Password = "test-password"

// NewMirror clones remote into a fresh mirror inside a temporary directory.
func NewMirror(t testing.TB, remote *Remote) *gitservice.Mirror {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "mirror.git")
	m, err := gitservice.OpenMirror(context.Background(), Runner(), dir, remote.Dir)
	if err != nil {
		t.Fatalf("open mirror: %v", err)
	}
	return m
}

// NewStore opens an empty database inside a temporary directory.
func NewStore(t testing.TB) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "specide.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// API is a running Spec IDE API server backed by a real git mirror and a
// real database.
type API struct {
	Remote *Remote
	Mirror *gitservice.Mirror
	Clones *gitservice.Clones
	Store  *store.Store
	// Client is signed in as a viewer.
	Client *apiclient.ClientWithResponses
	// HTTP is the plain HTTP client behind Client, for hand-made requests.
	HTTP *http.Client
	URL  string

	users atomic.Int64
}

// NewAPI starts the API against remote. The server is closed when the test ends.
func NewAPI(t testing.TB, remote *Remote) *API {
	t.Helper()
	a := &API{Remote: remote, Mirror: NewMirror(t, remote), Store: NewStore(t)}
	a.Clones = gitservice.NewClones(a.Mirror, filepath.Join(t.TempDir(), "users"), remote.Dir)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(httpapi.NewHandler(a.Mirror, a.Clones, a.Store, log, false))
	t.Cleanup(srv.Close)
	a.URL = srv.URL
	a.Client, a.HTTP = a.signIn(t, store.Viewer)
	return a
}

// AddUser creates a user with Password and a unique login, and returns the login.
func (a *API) AddUser(t testing.TB, role store.Role) string {
	t.Helper()
	hash, err := auth.HashPassword(Password)
	if err != nil {
		t.Fatal(err)
	}
	login := fmt.Sprintf("%s%d", role, a.users.Add(1))
	_, err = a.Store.CreateUser(context.Background(), store.User{
		Login: login, Name: "Test " + login, Email: login + "@example.com", Role: role, PasswordHash: hash,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return login
}

// SignIn creates a user with role and returns a client holding their session.
func (a *API) SignIn(t testing.TB, role store.Role) *apiclient.ClientWithResponses {
	t.Helper()
	c, _ := a.signIn(t, role)
	return c
}

func (a *API) signIn(t testing.TB, role store.Role) (*apiclient.ClientWithResponses, *http.Client) {
	t.Helper()
	c, hc := a.anonymous(t)
	resp, err := c.LoginWithResponse(context.Background(), apiclient.LoginJSONRequestBody{Login: a.AddUser(t, role), Password: Password})
	if err != nil || resp.StatusCode() != http.StatusOK {
		t.Fatalf("sign in: %v %s", err, resp.Body)
	}
	return c, hc
}

// Anonymous returns a client without a session. It keeps cookies, like a
// browser, so a login through it signs it in.
func (a *API) Anonymous(t testing.TB) *apiclient.ClientWithResponses {
	t.Helper()
	c, _ := a.anonymous(t)
	return c
}

func (a *API) anonymous(t testing.TB) (*apiclient.ClientWithResponses, *http.Client) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar}
	c, err := apiclient.NewClientWithResponses(a.URL,
		apiclient.WithHTTPClient(hc),
		// The browser client sends JSON on every write; bodiless ones like logout need the header too.
		apiclient.WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
			if r.Method != http.MethodGet && r.Header.Get("Content-Type") == "" {
				r.Header.Set("Content-Type", "application/json")
			}
			return nil
		}))
	if err != nil {
		t.Fatalf("api client: %v", err)
	}
	return c, hc
}

// Sync fetches new remote commits into the mirror, as the background loop
// of the server does.
func (a *API) Sync(t testing.TB) {
	t.Helper()
	if err := a.Mirror.Sync(context.Background()); err != nil {
		t.Fatalf("sync mirror: %v", err)
	}
}
