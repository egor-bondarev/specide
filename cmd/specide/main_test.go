package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRoutes_SplitsAPIAndFrontend(t *testing.T) {
	named := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(name)) })
	}
	mux := routes(named("api"), named("ui"))

	tests := []struct {
		url  string
		want string
	}{
		{"/api/branches", "api"},
		{"/api/unknown", "api"},
		{"/", "ui"},
		{"/specs/payments", "ui"},
		{"/apifoo", "ui"},
		{"/assets/app.js", "ui"},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.url, nil))
			require.Equal(t, tt.want, rec.Body.String())
		})
	}
}
