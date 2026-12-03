package httpapi

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/egor-bondarev/specide/internal/auth"
	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/store"
)

// Users is the account and session storage. *store.Store implements it.
type Users interface {
	UserByLogin(ctx context.Context, login string) (store.User, error)
	CreateSession(ctx context.Context, tokenHash []byte, userID int64, expires time.Time) error
	SessionUser(ctx context.Context, tokenHash []byte, now time.Time) (store.User, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error
}

const (
	cookieName = "specide_session"
	sessionTTL = 30 * 24 * time.Hour
)

// publicPaths answer without a session.
var publicPaths = map[string]bool{"/api/login": true}

type sessionKey struct{}

type session struct {
	user      store.User
	tokenHash []byte
}

// guard runs before routing and parameter parsing, so a request without a session gets 401 and nothing else.
// Writes must be JSON: with SameSite=Lax this blocks cross-site form posts (CSRF) without tokens.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, Error{Code: UNSUPPORTEDMEDIATYPE, Message: "request body must be application/json"})
				return
			}
		}
		// A saved file is at most MaxFileSize; JSON escaping can grow it, hence the headroom.
		r.Body = http.MaxBytesReader(w, r.Body, 4*gitservice.MaxFileSize)
		if publicPaths[r.URL.Path] {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, unauthenticated)
			return
		}
		hash := auth.HashToken(c.Value)
		u, err := s.users.SessionUser(r.Context(), hash, time.Now())
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, unauthenticated)
			return
		}
		if err != nil {
			s.log.ErrorContext(r.Context(), "session lookup", "err", err)
			writeError(w, http.StatusInternalServerError, internalError)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, session{user: u, tokenHash: hash})))
	})
}

var (
	unauthenticated    = Error{Code: UNAUTHENTICATED, Message: "sign in first"}
	invalidCredentials = Error{Code: INVALIDCREDENTIALS, Message: "wrong login or password"}
)

func currentSession(ctx context.Context) session {
	return ctx.Value(sessionKey{}).(session)
}

func (s *server) Login(ctx context.Context, req LoginRequestObject) (LoginResponseObject, error) {
	u, err := s.users.UserByLogin(ctx, strings.ToLower(req.Body.Login))
	if errors.Is(err, store.ErrNotFound) {
		auth.BurnPasswordCheck(req.Body.Password)
		return Login401JSONResponse(invalidCredentials), nil
	}
	if err != nil {
		s.log.ErrorContext(ctx, "login", "err", err)
		return Login500JSONResponse(internalError), nil
	}
	ok, err := auth.CheckPassword(u.PasswordHash, req.Body.Password)
	if err != nil {
		s.log.ErrorContext(ctx, "login: stored password hash", "login", u.Login, "err", err)
		return Login500JSONResponse(internalError), nil
	}
	if !ok {
		return Login401JSONResponse(invalidCredentials), nil
	}

	token := auth.NewToken()
	expires := time.Now().Add(sessionTTL)
	if err := s.users.CreateSession(ctx, auth.HashToken(token), u.ID, expires); err != nil {
		s.log.ErrorContext(ctx, "create session", "err", err)
		return Login500JSONResponse(internalError), nil
	}
	cookie := s.cookie(token, int(sessionTTL.Seconds()))
	return Login200JSONResponse{Body: toUser(u), Headers: Login200ResponseHeaders{SetCookie: &cookie}}, nil
}

func (s *server) Logout(ctx context.Context, _ LogoutRequestObject) (LogoutResponseObject, error) {
	if err := s.users.DeleteSession(ctx, currentSession(ctx).tokenHash); err != nil {
		s.log.ErrorContext(ctx, "logout", "err", err)
		return Logout500JSONResponse(internalError), nil
	}
	cookie := s.cookie("", -1)
	return Logout204Response{Headers: Logout204ResponseHeaders{SetCookie: &cookie}}, nil
}

func (s *server) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	return GetMe200JSONResponse(toUser(currentSession(ctx).user)), nil
}

// cookie builds the session cookie; maxAge < 0 deletes it.
func (s *server) cookie(token string, maxAge int) string {
	return (&http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secureCookie,
		SameSite: http.SameSiteLaxMode,
	}).String()
}

func toUser(u store.User) User {
	return User{Login: u.Login, Name: u.Name, Email: u.Email, Role: UserRole(u.Role)}
}
