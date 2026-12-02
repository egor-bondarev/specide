// Package httpapi implements the HTTP API described in api/openapi.yaml.
// Routing, parameter parsing and response types are generated into
// api.gen.go; this file only maps requests to the git layer and errors to
// HTTP responses.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/pathguard"
)

// Repository is the read-only view of the remote repository the API serves.
// *gitservice.Mirror implements it.
type Repository interface {
	Branches(ctx context.Context) (gitservice.BranchList, error)
	ListFiles(ctx context.Context, branch string) (gitservice.Tree, error)
	ReadFile(ctx context.Context, branch, path string) (gitservice.File, error)
}

// NewHandler returns the HTTP handler for all /api routes. secureCookie
// marks the session cookie Secure; turn it on behind HTTPS.
func NewHandler(repo Repository, users Users, log *slog.Logger, secureCookie bool) http.Handler {
	s := &server{repo: repo, users: users, log: log, secureCookie: secureCookie}
	strict := NewStrictHandlerWithOptions(s, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  s.requestError,
		ResponseErrorHandlerFunc: s.responseError,
	})
	return s.guard(HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseRouter:       http.NewServeMux(),
		ErrorHandlerFunc: s.requestError,
	}))
}

type server struct {
	repo         Repository
	users        Users
	log          *slog.Logger
	secureCookie bool
}

var _ StrictServerInterface = (*server)(nil)

func (s *server) ListBranches(ctx context.Context, _ ListBranchesRequestObject) (ListBranchesResponseObject, error) {
	list, err := s.repo.Branches(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "list branches", "err", err)
		return ListBranches500JSONResponse(internalError), nil
	}
	branches := make([]Branch, 0, len(list.Branches))
	for _, b := range list.Branches {
		branches = append(branches, Branch{Name: b.Name, Commit: b.Commit})
	}
	return ListBranches200JSONResponse{DefaultBranch: list.Default, Branches: branches}, nil
}

func (s *server) ListFiles(ctx context.Context, req ListFilesRequestObject) (ListFilesResponseObject, error) {
	tree, err := s.repo.ListFiles(ctx, req.Params.Branch)
	if err != nil {
		status, body := s.mapError(ctx, err)
		switch status {
		case http.StatusBadRequest:
			return ListFiles400JSONResponse{body}, nil
		case http.StatusNotFound:
			return ListFiles404JSONResponse(body), nil
		default:
			return ListFiles500JSONResponse(body), nil
		}
	}
	files := make([]FileEntry, 0, len(tree.Files))
	for _, p := range tree.Files {
		files = append(files, FileEntry{Path: p})
	}
	return ListFiles200JSONResponse{Branch: tree.Branch, Commit: tree.Commit, Files: files}, nil
}

func (s *server) GetFile(ctx context.Context, req GetFileRequestObject) (GetFileResponseObject, error) {
	f, err := s.repo.ReadFile(ctx, req.Params.Branch, req.Params.Path)
	if err != nil {
		status, body := s.mapError(ctx, err)
		switch status {
		case http.StatusBadRequest:
			return GetFile400JSONResponse{body}, nil
		case http.StatusNotFound:
			return GetFile404JSONResponse(body), nil
		default:
			return GetFile500JSONResponse(body), nil
		}
	}
	return GetFile200JSONResponse{
		Branch:  f.Branch,
		Commit:  f.Commit,
		Path:    f.Path,
		Blob:    f.Blob,
		Content: f.Content,
	}, nil
}

var internalError = Error{Code: INTERNAL, Message: "internal error"}

// mapError turns a git layer error into an HTTP status and an API error.
// Messages of internal errors are logged, not returned: they may contain
// paths and remote URLs.
func (s *server) mapError(ctx context.Context, err error) (int, ErrorJSONResponse) {
	switch {
	case errors.Is(err, gitservice.ErrInvalidBranch):
		return http.StatusBadRequest, ErrorJSONResponse{Code: INVALIDBRANCH, Message: err.Error()}
	case errors.Is(err, pathguard.ErrInvalid):
		return http.StatusBadRequest, ErrorJSONResponse{Code: INVALIDPATH, Message: err.Error()}
	case errors.Is(err, gitservice.ErrUnsupportedFile):
		return http.StatusBadRequest, ErrorJSONResponse{Code: UNSUPPORTEDFILE, Message: err.Error()}
	case errors.Is(err, gitservice.ErrBranchNotFound):
		return http.StatusNotFound, ErrorJSONResponse{Code: BRANCHNOTFOUND, Message: err.Error()}
	case errors.Is(err, gitservice.ErrFileNotFound):
		return http.StatusNotFound, ErrorJSONResponse{Code: FILENOTFOUND, Message: err.Error()}
	default:
		s.log.ErrorContext(ctx, "request failed", "err", err)
		return http.StatusInternalServerError, ErrorJSONResponse(internalError)
	}
}

// requestError answers malformed requests, such as a missing required
// query parameter, with the same JSON error shape as every other error.
func (s *server) requestError(w http.ResponseWriter, _ *http.Request, err error) {
	writeError(w, http.StatusBadRequest, Error{Code: INVALIDREQUEST, Message: err.Error()})
}

func (s *server) responseError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.ErrorContext(r.Context(), "write response", "err", err)
	writeError(w, http.StatusInternalServerError, internalError)
}

func writeError(w http.ResponseWriter, status int, body Error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
