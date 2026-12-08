package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/auth"
	"github.com/MrNechev/CiganskaTorba/internal/config"
)

func (a *API) secureCookie(r *http.Request) bool {
	switch a.Config.CookieSecure {
	case config.CookieSecureTrue:
		return true
	case config.CookieSecureFalse:
		return false
	default:
		return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	}
}

func (a *API) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, exp time.Time) {
	c := &http.Cookie{ //nolint:gosec // Secure is set per CT_COOKIE_SECURE (plain-HTTP LAN installs are supported)
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   a.secureCookie(r),
	}
	if token == "" {
		c.MaxAge = -1
	} else {
		c.Expires = exp
		c.MaxAge = int(time.Until(exp).Seconds())
	}
	http.SetCookie(w, c)
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !ReadJSONLimit(w, r, &req, 64<<10) {
		return
	}
	token, sess, err := a.Auth.Login(r.Context(), req.Username, req.Password, ClientIP(r), r.UserAgent())
	var rl *auth.RateLimitedError
	switch {
	case errors.As(err, &rl):
		w.Header().Set("Retry-After", strconv.Itoa(int(rl.RetryAfter.Seconds())+1))
		WriteError(w, http.StatusTooManyRequests, rl.Error())
		return
	case errors.Is(err, auth.ErrBadCredentials):
		WriteError(w, http.StatusUnauthorized, err.Error())
		return
	case err != nil:
		a.Internal(w, r, err)
		return
	}
	a.setSessionCookie(w, r, token, sess.ExpiresAt)
	WriteJSON(w, http.StatusOK, map[string]any{"username": a.Config.Username, "expires_at": sess.ExpiresAt})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		if err := a.Auth.Logout(r.Context(), c.Value); err != nil {
			a.Internal(w, r, err)
			return
		}
	}
	a.setSessionCookie(w, r, "", time.Time{})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	sess, err := a.sessionFromRequest(r)
	if err != nil {
		a.authError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"username": a.Config.Username, "expires_at": sess.ExpiresAt, "version": a.Version,
	})
}
