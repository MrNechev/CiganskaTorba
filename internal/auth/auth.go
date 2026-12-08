package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/config"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
)

// Errors returned by Login.
var (
	ErrBadCredentials = errors.New("invalid username or password")
	ErrNoSession      = errors.New("not logged in")
)

// RateLimitedError is returned when an IP has to wait before trying again.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("too many failed logins, try again in %s", e.RetryAfter.Round(time.Second))
}

// Rate-limit policy: the first freeAttempts failures within window are free;
// after that each further attempt must wait 2^(n-freeAttempts) seconds since
// the last failure, capped at maxBackoff.
const (
	freeAttempts = 5
	window       = 15 * time.Minute
	maxBackoff   = 15 * time.Minute
	touchEvery   = time.Hour
	// TokenPrefix starts every API token so they are easy to recognise (and to scan for).
	TokenPrefix = "ct_"
)

// Service implements login, sessions and API tokens.
type Service struct {
	cfg *config.Config
	st  *store.Store
	log *slog.Logger
	now func() time.Time
}

// New creates the auth service.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Service {
	return &Service{cfg: cfg, st: st, log: log, now: time.Now}
}

// Session is an authenticated browser session.
type Session struct {
	ID        string
	ExpiresAt time.Time
}

// CheckRateLimit returns a *RateLimitedError if ip must wait.
func (s *Service) CheckRateLimit(ctx context.Context, ip string) error {
	now := s.now()
	fails, err := s.st.RecentLoginFailures(ctx, db.RecentLoginFailuresParams{Ip: ip, At: now.Add(-window).UnixMilli()})
	if err != nil {
		return err
	}
	if wait := backoff(len(fails), fails, now); wait > 0 {
		return &RateLimitedError{RetryAfter: wait}
	}
	return nil
}

func backoff(n int, fails []int64, now time.Time) time.Duration {
	if n < freeAttempts {
		return 0
	}
	exp := n - freeAttempts
	d := time.Duration(math.Min(math.Pow(2, float64(exp)), maxBackoff.Seconds())) * time.Second
	last := time.UnixMilli(fails[len(fails)-1])
	if wait := last.Add(d).Sub(now); wait > 0 {
		return wait
	}
	return 0
}

// Login verifies credentials and creates a session, returning the raw token
// to put in the cookie.
func (s *Service) Login(ctx context.Context, username, password, ip, userAgent string) (token string, sess Session, err error) {
	if err := s.CheckRateLimit(ctx, ip); err != nil {
		return "", Session{}, err
	}
	ok, err := s.verify(username, password)
	if err != nil {
		return "", Session{}, err
	}
	if !ok {
		if err := s.st.RecordLoginFailure(ctx, db.RecordLoginFailureParams{Ip: ip, At: s.now().UnixMilli()}); err != nil {
			return "", Session{}, err
		}
		s.log.Warn("failed login", "ip", ip, "username", username)
		return "", Session{}, ErrBadCredentials
	}
	if err := s.st.ClearLoginFailures(ctx, ip); err != nil {
		return "", Session{}, err
	}
	token, id, err := newToken("")
	if err != nil {
		return "", Session{}, err
	}
	now := s.now()
	exp := now.Add(s.cfg.SessionTTL)
	if len(userAgent) > 512 {
		userAgent = userAgent[:512]
	}
	err = s.st.CreateSession(ctx, db.CreateSessionParams{
		ID: id, CreatedAt: now.UnixMilli(), ExpiresAt: exp.UnixMilli(), LastSeenAt: now.UnixMilli(),
		Ip: ip, UserAgent: userAgent,
	})
	if err != nil {
		return "", Session{}, err
	}
	s.log.Info("login", "ip", ip)
	return token, Session{ID: id, ExpiresAt: exp}, nil
}

func (s *Service) verify(username, password string) (bool, error) {
	userOK := ConstantTimeEqual(username, s.cfg.Username)
	var passOK bool
	if s.cfg.PasswordHash != "" {
		ok, err := VerifyHash(s.cfg.PasswordHash, password)
		if err != nil {
			return false, err
		}
		passOK = ok
	} else {
		// Hash both sides so the comparison is constant-time regardless of length.
		a := sha256.Sum256([]byte(password))
		b := sha256.Sum256([]byte(s.cfg.Password))
		passOK = ConstantTimeEqual(string(a[:]), string(b[:]))
	}
	return userOK && passOK, nil
}

// Session validates a session token and slides its expiry.
func (s *Service) Session(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrNoSession
	}
	id := hashToken(token)
	row, err := s.st.GetSession(ctx, id)
	if store.IsNotFound(err) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, err
	}
	now := s.now()
	if now.UnixMilli() > row.ExpiresAt {
		_ = s.st.DeleteSession(ctx, id)
		return Session{}, ErrNoSession
	}
	exp := time.UnixMilli(row.ExpiresAt)
	if now.Sub(time.UnixMilli(row.LastSeenAt)) > touchEvery {
		exp = now.Add(s.cfg.SessionTTL)
		if err := s.st.TouchSession(ctx, db.TouchSessionParams{LastSeenAt: now.UnixMilli(), ExpiresAt: exp.UnixMilli(), ID: id}); err != nil {
			s.log.Warn("touch session", "err", err)
		}
	}
	return Session{ID: id, ExpiresAt: exp}, nil
}

// Logout deletes the session behind token.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.st.DeleteSession(ctx, hashToken(token))
}

// Cleanup deletes expired sessions and old login attempts.
func (s *Service) Cleanup(ctx context.Context) error {
	now := s.now()
	if _, err := s.st.DeleteExpiredSessions(ctx, now.UnixMilli()); err != nil {
		return err
	}
	return s.st.DeleteOldLoginFailures(ctx, now.Add(-24*time.Hour).UnixMilli())
}

// APIToken is a token as listed (never with its secret).
type APIToken struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func toAPIToken(t db.ApiToken) APIToken {
	out := APIToken{ID: t.ID, Name: t.Name, Prefix: t.Prefix, CreatedAt: time.UnixMilli(t.CreatedAt)}
	if t.LastUsedAt != nil {
		lu := time.UnixMilli(*t.LastUsedAt)
		out.LastUsedAt = &lu
	}
	return out
}

// CreateToken creates an API token. The raw token is returned only here.
func (s *Service) CreateToken(ctx context.Context, name string) (string, APIToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return "", APIToken{}, errors.New("token name must be 1-100 characters")
	}
	raw, hash, err := newToken(TokenPrefix)
	if err != nil {
		return "", APIToken{}, err
	}
	row, err := s.st.CreateAPIToken(ctx, db.CreateAPITokenParams{
		Name: name, Hash: hash, Prefix: raw[:len(TokenPrefix)+6], CreatedAt: s.now().UnixMilli(),
	})
	if err != nil {
		return "", APIToken{}, err
	}
	return raw, toAPIToken(row), nil
}

// ListTokens lists API tokens.
func (s *Service) ListTokens(ctx context.Context) ([]APIToken, error) {
	rows, err := s.st.ListAPITokens(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]APIToken, 0, len(rows))
	for _, r := range rows {
		out = append(out, toAPIToken(r))
	}
	return out, nil
}

// DeleteToken revokes a token.
func (s *Service) DeleteToken(ctx context.Context, id int64) (bool, error) {
	n, err := s.st.DeleteAPIToken(ctx, id)
	return n > 0, err
}

// VerifyToken checks a bearer token and records its use.
func (s *Service) VerifyToken(ctx context.Context, raw string) (APIToken, error) {
	if !strings.HasPrefix(raw, TokenPrefix) {
		return APIToken{}, ErrNoSession
	}
	row, err := s.st.GetAPITokenByHash(ctx, hashToken(raw))
	if store.IsNotFound(err) {
		return APIToken{}, ErrNoSession
	}
	if err != nil {
		return APIToken{}, err
	}
	now := s.now().UnixMilli()
	if err := s.st.TouchAPIToken(ctx, db.TouchAPITokenParams{LastUsedAt: &now, ID: row.ID}); err != nil {
		s.log.Warn("touch token", "err", err)
	}
	return toAPIToken(row), nil
}

func newToken(prefix string) (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = prefix + base64.RawURLEncoding.EncodeToString(b)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
