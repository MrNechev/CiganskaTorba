// Package api implements the JSON/SSE API mounted at /api/v1.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/MrNechev/CiganskaTorba/internal/auth"
	"github.com/MrNechev/CiganskaTorba/internal/config"
	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/library"
	"github.com/MrNechev/CiganskaTorba/internal/notify"
	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/scheduler"
	"github.com/MrNechev/CiganskaTorba/internal/secrets"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/toolbox"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// SessionCookie is the name of the session cookie.
const SessionCookie = "ct_session"

// Deps are the services the API needs. Optional services may be nil while the
// corresponding milestone is not wired in.
type Deps struct {
	Config    *config.Config
	Logger    *slog.Logger
	Store     *store.Store
	Auth      *auth.Service
	Roots     *fsroots.Roots
	Tools     *tools.Registry
	Jobs      *jobs.Service
	Runner    *runner.Runner
	Hub       *runner.Hub
	Secrets   *secrets.Service
	Library   *library.Service
	Scheduler *scheduler.Service
	Toolbox   *toolbox.Toolbox
	Notifier  *notify.Notifier
	Version   string
	Commit    string
	Ext       []func(*API) // extra route registrations
}

// API is the HTTP API.
type API struct {
	Deps
	mux *http.ServeMux
}

// New builds the API handler.
func New(d Deps) *API {
	a := &API{Deps: d, mux: http.NewServeMux()}
	a.routes()
	for _, ext := range d.Ext {
		ext(a)
	}
	return a
}

// ServeHTTP implements http.Handler with CSRF protection in front of the mux.
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.csrf().ServeHTTP(w, r)
}

// Handle registers a session-authenticated route.
func (a *API) Handle(pattern string, h http.HandlerFunc) { a.mux.Handle(pattern, a.requireSession(h)) }

// HandleToken registers a route that accepts a session or a bearer API token.
func (a *API) HandleToken(pattern string, h http.HandlerFunc) {
	a.mux.Handle(pattern, a.requireSessionOrToken(h))
}

// HandlePublic registers an unauthenticated route.
func (a *API) HandlePublic(pattern string, h http.HandlerFunc) { a.mux.Handle(pattern, h) }

func (a *API) routes() {
	a.HandlePublic("GET /version", a.getVersion)
	a.HandlePublic("POST /auth/login", a.login)
	a.HandlePublic("POST /auth/logout", a.logout)
	a.Handle("GET /auth/me", a.me)

	a.Handle("GET /roots", a.listRoots)
	a.Handle("GET /fs/browse", a.browse)
	a.Handle("POST /fs/mkdir", a.mkdir)
	a.Handle("POST /fs/resolve", a.resolvePath)

	if a.Tools != nil {
		a.toolRoutes()
	}
	if a.Jobs != nil {
		a.jobRoutes()
	}
	if a.Secrets != nil {
		a.secretRoutes()
	}
	if a.Library != nil {
		a.libraryRoutes()
	}
	if a.Scheduler != nil {
		a.scheduleRoutes()
	}
	if a.Jobs != nil {
		a.systemRoutes()
	}

	a.Handle("GET /tokens", a.listTokens)
	a.Handle("POST /tokens", a.createToken)
	a.Handle("DELETE /tokens/{id}", a.deleteToken)

	a.Handle("GET /bookmarks", a.listBookmarks)
	a.Handle("POST /bookmarks", a.createBookmark)
	a.Handle("DELETE /bookmarks/{id}", a.deleteBookmark)

	a.HandlePublic("/", func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusNotFound, "not found")
	})
}

// ---- CSRF -------------------------------------------------------------------

type ctxKey int

const (
	ctxAuthKind ctxKey = iota
	ctxToken
)

type authKind int

const (
	authSession authKind = iota + 1
	authToken
)

func (a *API) csrf() http.Handler {
	cop := http.NewCrossOriginProtection()
	if a.Config != nil {
		for _, o := range a.Config.TrustedOrigins {
			if err := cop.AddTrustedOrigin(o); err != nil && a.Logger != nil {
				a.Logger.Warn("ignoring trusted origin", "origin", o, "err", err)
			}
		}
	}
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusForbidden, "cross-origin request rejected")
	}))
	return cop.Handler(a.mux)
}

// requireSameOriginHeaders enforces that a cookie-authenticated, state-changing
// request carries Origin or Sec-Fetch-Site. CrossOriginProtection lets requests
// without either header through (they are not from a browser); a session
// cookie, however, only ever comes from a browser, which always sends them.
func requireSameOriginHeaders(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	return r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != ""
}

// ---- auth middleware ----------------------------------------------------------

func (a *API) sessionFromRequest(r *http.Request) (auth.Session, error) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return auth.Session{}, auth.ErrNoSession
	}
	return a.Auth.Session(r.Context(), c.Value)
}

func (a *API) requireSession(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := a.sessionFromRequest(r); err != nil {
			a.authError(w, err)
			return
		}
		if !requireSameOriginHeaders(r) {
			WriteError(w, http.StatusForbidden, "missing Origin / Sec-Fetch-Site header")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), ctxAuthKind, authSession)))
	})
}

func (a *API) requireSessionOrToken(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			tok, err := a.Auth.VerifyToken(r.Context(), strings.TrimSpace(bearer))
			if err != nil {
				a.authError(w, err)
				return
			}
			ctx := context.WithValue(r.Context(), ctxAuthKind, authToken)
			h(w, r.WithContext(context.WithValue(ctx, ctxToken, tok)))
			return
		}
		a.requireSession(h).ServeHTTP(w, r)
	})
}

// requestVia describes how a request was authenticated: "ui" or "token:<name>".
func requestVia(r *http.Request) string {
	if tok, ok := r.Context().Value(ctxToken).(auth.APIToken); ok {
		return "token:" + tok.Name
	}
	return "ui"
}

func (a *API) authError(w http.ResponseWriter, err error) {
	if errors.Is(err, auth.ErrNoSession) {
		WriteError(w, http.StatusUnauthorized, "not logged in")
		return
	}
	a.Logger.Error("auth check failed", "err", err)
	WriteError(w, http.StatusInternalServerError, "internal error")
}

// ---- helpers ------------------------------------------------------------------

// ErrorBody is the JSON error format.
type ErrorBody struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// WriteError writes a JSON error.
func WriteError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, ErrorBody{Error: msg})
}

// WriteFieldErrors writes a 400 with per-field messages.
func WriteFieldErrors(w http.ResponseWriter, msg string, fields map[string]string) {
	WriteJSON(w, http.StatusBadRequest, ErrorBody{Error: msg, Fields: fields})
}

// ReadJSON decodes the request body (max 4 MiB) into v.
func ReadJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return ReadJSONLimit(w, r, v, 4<<20)
}

// ReadJSONLimit decodes the request body with a size limit.
func ReadJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		switch {
		case errors.As(err, &mbe):
			WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
		case errors.Is(err, io.EOF):
			WriteError(w, http.StatusBadRequest, "empty request body")
		default:
			WriteError(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON: %v", err))
		}
		return false
	}
	return true
}

// ClientIP is the request's remote IP (no proxy headers are trusted).
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Internal logs err and writes a generic 500.
func (a *API) Internal(w http.ResponseWriter, r *http.Request, err error) {
	a.Logger.Error("api error", "method", r.Method, "path", r.URL.Path, "err", err)
	WriteError(w, http.StatusInternalServerError, "internal error: "+err.Error())
}

func (a *API) getVersion(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]string{"version": a.Version, "commit": a.Commit})
}
