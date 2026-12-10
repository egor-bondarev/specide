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
	"slices"
	"strings"

	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/pathguard"
	"github.com/egor-bondarev/specide/internal/store"
)

// Repository is the read-only view of the remote repository the API serves.
// *gitservice.Mirror implements it.
type Repository interface {
	Branches(ctx context.Context) (gitservice.BranchList, error)
	ListFiles(ctx context.Context, branch string) (gitservice.Tree, error)
	ReadFile(ctx context.Context, branch, path string) (gitservice.File, error)
}

// Workspaces are the working clones of editors, addressed by user id.
// *gitservice.Clones implements it. Reads of a branch that is not checked out
// in the clone return gitservice.ErrNotCheckedOut.
type Workspaces interface {
	ListFiles(ctx context.Context, user int64, branch string) (gitservice.Tree, error)
	ReadFile(ctx context.Context, user int64, branch, path string) (gitservice.File, error)
	WriteFile(ctx context.Context, user int64, path, content, baseBlob string) (gitservice.File, error)
	Restore(ctx context.Context, user int64, path string) (gitservice.File, error)
	Status(ctx context.Context, user int64) (gitservice.Status, error)
	ReadCommitted(ctx context.Context, user int64, branch, path string) (gitservice.File, error)
	Commit(ctx context.Context, user int64, author gitservice.Author, message string, files []gitservice.CommitFile) (string, error)
	Branches(ctx context.Context, user int64) ([]gitservice.Branch, error)
	SwitchBranch(ctx context.Context, user int64, branch string) (gitservice.Status, error)
	CreateBranch(ctx context.Context, user int64, branch string) (gitservice.Status, error)
	Fetch(ctx context.Context, user int64) (gitservice.Status, error)
	Push(ctx context.Context, user int64) (gitservice.Status, error)
	Pull(ctx context.Context, user int64) (gitservice.Status, error)
}

// NewHandler returns the HTTP handler for all /api routes. secureCookie
// marks the session cookie Secure; turn it on behind HTTPS.
func NewHandler(repo Repository, clones Workspaces, users Users, log *slog.Logger, secureCookie bool) http.Handler {
	s := &server{repo: repo, clones: clones, users: users, log: log, secureCookie: secureCookie}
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
	clones       Workspaces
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
	if u := currentSession(ctx).user; u.Role == store.Editor {
		local, err := s.clones.Branches(ctx, u.ID)
		if err != nil {
			s.log.ErrorContext(ctx, "list clone branches", "err", err)
			return ListBranches500JSONResponse(internalError), nil
		}
		for _, b := range local {
			if !slices.ContainsFunc(list.Branches, func(r gitservice.Branch) bool { return r.Name == b.Name }) {
				list.Branches = append(list.Branches, b)
			}
		}
		slices.SortFunc(list.Branches, func(a, b gitservice.Branch) int { return strings.Compare(a.Name, b.Name) })
	}
	branches := make([]Branch, 0, len(list.Branches))
	for _, b := range list.Branches {
		branches = append(branches, Branch{Name: b.Name, Commit: b.Commit})
	}
	return ListBranches200JSONResponse{DefaultBranch: list.Default, Branches: branches}, nil
}

func (s *server) CreateBranch(ctx context.Context, req CreateBranchRequestObject) (CreateBranchResponseObject, error) {
	u := currentSession(ctx).user
	if u.Role != store.Editor {
		return CreateBranch403JSONResponse(forbidden), nil
	}
	st, err := s.clones.CreateBranch(ctx, u.ID, req.Body.Name)
	if err != nil {
		status, body := s.mapError(ctx, err)
		switch status {
		case http.StatusBadRequest:
			return CreateBranch400JSONResponse{body}, nil
		case http.StatusConflict:
			return CreateBranch409JSONResponse(body), nil
		default:
			return CreateBranch500JSONResponse(body), nil
		}
	}
	return CreateBranch201JSONResponse(apiStatus(st)), nil
}

func (s *server) SwitchBranch(ctx context.Context, req SwitchBranchRequestObject) (SwitchBranchResponseObject, error) {
	u := currentSession(ctx).user
	if u.Role != store.Editor {
		return SwitchBranch403JSONResponse(forbidden), nil
	}
	st, err := s.clones.SwitchBranch(ctx, u.ID, req.Body.Name)
	if err != nil {
		status, body := s.mapError(ctx, err)
		switch status {
		case http.StatusBadRequest:
			return SwitchBranch400JSONResponse{body}, nil
		case http.StatusNotFound:
			return SwitchBranch404JSONResponse(body), nil
		case http.StatusConflict:
			return SwitchBranch409JSONResponse(body), nil
		default:
			return SwitchBranch500JSONResponse(body), nil
		}
	}
	return SwitchBranch200JSONResponse(apiStatus(st)), nil
}

func (s *server) ListFiles(ctx context.Context, req ListFilesRequestObject) (ListFilesResponseObject, error) {
	tree, err := s.listFiles(ctx, req.Params.Branch)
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
	if req.Params.Ref != nil && !req.Params.Ref.Valid() {
		return GetFile400JSONResponse{ErrorJSONResponse{Code: INVALIDREQUEST, Message: "ref must be HEAD"}}, nil
	}
	f, err := s.readFile(ctx, req.Params.Branch, req.Params.Path, req.Params.Ref != nil)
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
	return GetFile200JSONResponse(fileContent(f)), nil
}

// listFiles and readFile serve an editor's checked-out branch from their
// clone, so they see their saved edits, and everything else from the mirror.
func (s *server) listFiles(ctx context.Context, branch string) (gitservice.Tree, error) {
	if u := currentSession(ctx).user; u.Role == store.Editor {
		tree, err := s.clones.ListFiles(ctx, u.ID, branch)
		if !errors.Is(err, gitservice.ErrNotCheckedOut) {
			return tree, err
		}
	}
	return s.repo.ListFiles(ctx, branch)
}

// committed reads the file without saved edits; in the mirror there are none.
func (s *server) readFile(ctx context.Context, branch, path string, committed bool) (gitservice.File, error) {
	if u := currentSession(ctx).user; u.Role == store.Editor {
		read := s.clones.ReadFile
		if committed {
			read = s.clones.ReadCommitted
		}
		f, err := read(ctx, u.ID, branch, path)
		if !errors.Is(err, gitservice.ErrNotCheckedOut) {
			return f, err
		}
	}
	return s.repo.ReadFile(ctx, branch, path)
}

func (s *server) SaveFile(ctx context.Context, req SaveFileRequestObject) (SaveFileResponseObject, error) {
	u := currentSession(ctx).user
	if u.Role != store.Editor {
		return SaveFile403JSONResponse(forbidden), nil
	}
	f, err := s.clones.WriteFile(ctx, u.ID, req.Params.Path, req.Body.Content, req.Body.BaseBlob)
	if err != nil {
		status, body := s.mapError(ctx, err)
		switch status {
		case http.StatusBadRequest:
			return SaveFile400JSONResponse{body}, nil
		case http.StatusNotFound:
			return SaveFile404JSONResponse(body), nil
		case http.StatusConflict:
			return SaveFile409JSONResponse(body), nil
		default:
			return SaveFile500JSONResponse(body), nil
		}
	}
	return SaveFile200JSONResponse(fileContent(f)), nil
}

func (s *server) RestoreFile(ctx context.Context, req RestoreFileRequestObject) (RestoreFileResponseObject, error) {
	u := currentSession(ctx).user
	if u.Role != store.Editor {
		return RestoreFile403JSONResponse(forbidden), nil
	}
	f, err := s.clones.Restore(ctx, u.ID, req.Params.Path)
	if err != nil {
		status, body := s.mapError(ctx, err)
		switch status {
		case http.StatusBadRequest:
			return RestoreFile400JSONResponse{body}, nil
		case http.StatusNotFound:
			return RestoreFile404JSONResponse(body), nil
		default:
			return RestoreFile500JSONResponse(body), nil
		}
	}
	return RestoreFile200JSONResponse(fileContent(f)), nil
}

func (s *server) GetStatus(ctx context.Context, _ GetStatusRequestObject) (GetStatusResponseObject, error) {
	u := currentSession(ctx).user
	if u.Role != store.Editor {
		return GetStatus403JSONResponse(forbidden), nil
	}
	st, err := s.clones.Status(ctx, u.ID)
	if err != nil {
		s.log.ErrorContext(ctx, "status", "err", err)
		return GetStatus500JSONResponse(internalError), nil
	}
	return GetStatus200JSONResponse(apiStatus(st)), nil
}

func (s *server) FetchRemote(ctx context.Context, _ FetchRemoteRequestObject) (FetchRemoteResponseObject, error) {
	u := currentSession(ctx).user
	if u.Role != store.Editor {
		return FetchRemote403JSONResponse(forbidden), nil
	}
	st, err := s.clones.Fetch(ctx, u.ID)
	if err != nil {
		status, body := s.mapError(ctx, err)
		if status == http.StatusBadGateway {
			return FetchRemote502JSONResponse(body), nil
		}
		return FetchRemote500JSONResponse(body), nil
	}
	return FetchRemote200JSONResponse(apiStatus(st)), nil
}

func (s *server) Push(ctx context.Context, _ PushRequestObject) (PushResponseObject, error) {
	u := currentSession(ctx).user
	if u.Role != store.Editor {
		return Push403JSONResponse(forbidden), nil
	}
	st, err := s.clones.Push(ctx, u.ID)
	if err != nil {
		status, body := s.mapError(ctx, err)
		switch status {
		case http.StatusConflict:
			return Push409JSONResponse(body), nil
		case http.StatusBadGateway:
			return Push502JSONResponse(body), nil
		default:
			return Push500JSONResponse(body), nil
		}
	}
	return Push200JSONResponse(apiStatus(st)), nil
}

func (s *server) Pull(ctx context.Context, _ PullRequestObject) (PullResponseObject, error) {
	u := currentSession(ctx).user
	if u.Role != store.Editor {
		return Pull403JSONResponse(forbidden), nil
	}
	st, err := s.clones.Pull(ctx, u.ID)
	if err != nil {
		status, body := s.mapError(ctx, err)
		switch status {
		case http.StatusConflict:
			return Pull409JSONResponse(body), nil
		case http.StatusBadGateway:
			return Pull502JSONResponse(body), nil
		default:
			return Pull500JSONResponse(body), nil
		}
	}
	return Pull200JSONResponse(apiStatus(st)), nil
}

func apiStatus(st gitservice.Status) Status {
	files := make([]ChangedFile, 0, len(st.Files))
	for _, f := range st.Files {
		cf := ChangedFile{Path: f.Path, State: ChangedFileState(f.State)}
		if f.Blob != "" {
			cf.Blob = &f.Blob
		}
		files = append(files, cf)
	}
	out := Status{Branch: st.Branch, Ahead: st.Ahead, Behind: st.Behind, Files: files}
	if st.Upstream != "" {
		out.Upstream = &st.Upstream
	}
	return out
}

func (s *server) Commit(ctx context.Context, req CommitRequestObject) (CommitResponseObject, error) {
	u := currentSession(ctx).user
	if u.Role != store.Editor {
		return Commit403JSONResponse(forbidden), nil
	}
	files := make([]gitservice.CommitFile, 0, len(req.Body.Files))
	for _, f := range req.Body.Files {
		files = append(files, gitservice.CommitFile{Path: f.Path, Blob: f.Blob})
	}
	commit, err := s.clones.Commit(ctx, u.ID, gitservice.Author{Name: u.Name, Email: u.Email}, req.Body.Message, files)
	if err != nil {
		status, body := s.mapError(ctx, err)
		switch status {
		case http.StatusBadRequest:
			return Commit400JSONResponse{body}, nil
		case http.StatusConflict:
			return Commit409JSONResponse(body), nil
		default:
			return Commit500JSONResponse(body), nil
		}
	}
	return Commit200JSONResponse{Commit: commit}, nil
}

func fileContent(f gitservice.File) FileContent {
	return FileContent{Branch: f.Branch, Commit: f.Commit, Path: f.Path, Blob: f.Blob, Content: f.Content}
}

var (
	internalError = Error{Code: INTERNAL, Message: "internal error"}
	forbidden     = Error{Code: FORBIDDEN, Message: "only an editor can change files"}
)

// mapError turns a git layer error into an HTTP status and an API error.
// Messages of internal errors are logged, not returned: they may contain
// paths and remote URLs.
func (s *server) mapError(ctx context.Context, err error) (int, ErrorJSONResponse) {
	var conflict *gitservice.ConflictError
	var pullConflict *gitservice.PullConflictError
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
	case errors.Is(err, gitservice.ErrInvalidCommit):
		return http.StatusBadRequest, ErrorJSONResponse{Code: INVALIDCOMMIT, Message: err.Error()}
	case errors.Is(err, gitservice.ErrFileChanged):
		return http.StatusConflict, ErrorJSONResponse{Code: FILECHANGED, Message: err.Error()}
	case errors.Is(err, gitservice.ErrBranchExists):
		return http.StatusConflict, ErrorJSONResponse{Code: BRANCHEXISTS, Message: err.Error()}
	case errors.Is(err, gitservice.ErrPushRejected):
		return http.StatusConflict, ErrorJSONResponse{Code: PUSHREJECTED, Message: err.Error()}
	case errors.Is(err, gitservice.ErrPushDenied):
		return http.StatusConflict, ErrorJSONResponse{Code: PUSHDENIED, Message: err.Error()}
	case errors.Is(err, gitservice.ErrUncommittedChanges):
		return http.StatusConflict, ErrorJSONResponse{Code: UNCOMMITTEDCHANGES, Message: err.Error()}
	case errors.As(err, &pullConflict):
		return http.StatusConflict, ErrorJSONResponse{Code: PULLCONFLICT, Message: err.Error(), Files: &pullConflict.Files}
	case errors.Is(err, gitservice.ErrRemoteUnavailable):
		// The cause may hold the remote URL or SSH output: log it, do not return it.
		s.log.ErrorContext(ctx, "remote unavailable", "err", err)
		return http.StatusBadGateway, ErrorJSONResponse{Code: REMOTEUNAVAILABLE, Message: gitservice.ErrRemoteUnavailable.Error()}
	case errors.As(err, &conflict):
		return http.StatusConflict, ErrorJSONResponse{Code: SWITCHCONFLICT, Message: err.Error(), Files: &conflict.Files}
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
