package testutil

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/egor-bondarev/specide/internal/apiclient"
	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/httpapi"
)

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

// API is a running Spec IDE API server backed by a real git mirror.
type API struct {
	Remote *Remote
	Mirror *gitservice.Mirror
	Client *apiclient.ClientWithResponses
	URL    string
}

// NewAPI starts the API against remote and returns a typed client generated
// from api/openapi.yaml. The server is closed when the test ends.
func NewAPI(t testing.TB, remote *Remote) *API {
	t.Helper()
	mirror := NewMirror(t, remote)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(httpapi.NewHandler(mirror, log))
	t.Cleanup(srv.Close)

	client, err := apiclient.NewClientWithResponses(srv.URL)
	if err != nil {
		t.Fatalf("api client: %v", err)
	}
	return &API{Remote: remote, Mirror: mirror, Client: client, URL: srv.URL}
}

// Sync fetches new remote commits into the mirror, as the background loop
// of the server does.
func (a *API) Sync(t testing.TB) {
	t.Helper()
	if err := a.Mirror.Sync(context.Background()); err != nil {
		t.Fatalf("sync mirror: %v", err)
	}
}
