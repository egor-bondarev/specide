package webui_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/egor-bondarev/specide/internal/webui"
)

var build = fstest.MapFS{
	"index.html":         {Data: []byte("<!doctype html><title>Spec IDE</title>")},
	"assets/app-abc.js":  {Data: []byte("console.log(1)")},
	"assets/app-abc.css": {Data: []byte("body{}")},
	"favicon.svg":        {Data: []byte("<svg/>")},
	".gitkeep":           {Data: nil},
}

func get(t *testing.T, h http.Handler, method, url string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, url, nil))
	return rec
}

func TestServesIndexForAppRoutes(t *testing.T) {
	h := webui.NewHandler(build)
	for _, url := range []string{"/", "/index.html", "/specs/payments", "/?branch=main&path=README.md", "/a/b/c"} {
		t.Run(url, func(t *testing.T) {
			rec := get(t, h, http.MethodGet, url)

			require.Equal(t, http.StatusOK, rec.Code)
			require.Contains(t, rec.Body.String(), "<title>Spec IDE</title>")
			require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
			require.Equal(t, "text/html; charset=utf-8", rec.Header().Get("Content-Type"))
		})
	}
}

func TestServesHashedAssetsWithLongCache(t *testing.T) {
	rec := get(t, webui.NewHandler(build), http.MethodGet, "/assets/app-abc.js")

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "console.log(1)", rec.Body.String())
	require.Contains(t, rec.Header().Get("Content-Type"), "javascript")
	require.Equal(t, "public, max-age=31536000, immutable", rec.Header().Get("Cache-Control"))
}

func TestServesOtherFilesWithRevalidation(t *testing.T) {
	rec := get(t, webui.NewHandler(build), http.MethodGet, "/favicon.svg")

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
}

func TestMissingFileWithExtensionIsNotFound(t *testing.T) {
	// A missing script must not be answered with index.html: the browser would
	// try to run HTML as JavaScript and the real error would be hidden.
	for _, url := range []string{"/assets/old-123.js", "/robots.txt"} {
		t.Run(url, func(t *testing.T) {
			require.Equal(t, http.StatusNotFound, get(t, webui.NewHandler(build), http.MethodGet, url).Code)
		})
	}
}

func TestDotfilesAreNotServed(t *testing.T) {
	for _, url := range []string{"/.gitkeep", "/.git/config", "/assets/.hidden"} {
		t.Run(url, func(t *testing.T) {
			require.Equal(t, http.StatusNotFound, get(t, webui.NewHandler(build), http.MethodGet, url).Code)
		})
	}
}

func TestTraversalStaysInsideBuild(t *testing.T) {
	rec := get(t, webui.NewHandler(build), http.MethodGet, "/../../etc/passwd")

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "<title>Spec IDE</title>", "cleaned path falls back to the app, not the host file system")
}

func TestHeadReturnsHeadersOnly(t *testing.T) {
	rec := get(t, webui.NewHandler(build), http.MethodHead, "/")

	require.Equal(t, http.StatusOK, rec.Code)
	require.Empty(t, rec.Body.String())
}

func TestWriteMethodsAreRejected(t *testing.T) {
	rec := get(t, webui.NewHandler(build), http.MethodPost, "/")

	require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	require.Equal(t, "GET, HEAD", rec.Header().Get("Allow"))
}

func TestMissingBuildExplainsWhatToDo(t *testing.T) {
	rec := get(t, webui.NewHandler(fstest.MapFS{}), http.MethodGet, "/")

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Contains(t, rec.Body.String(), "make web")
}

func TestEmbeddedBuildIsServed(t *testing.T) {
	// Without a frontend build the embedded directory holds only .gitkeep and
	// the handler answers 503; with a build it serves index.html.
	rec := get(t, webui.Handler(), http.MethodGet, "/")

	require.Contains(t, []int{http.StatusOK, http.StatusServiceUnavailable}, rec.Code)
}
