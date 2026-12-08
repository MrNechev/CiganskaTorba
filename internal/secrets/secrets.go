package secrets

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
)

// Secret types.
const (
	TypeFile  = "file"
	TypeValue = "value"
)

// MaxSize is the largest secret accepted.
const MaxSize = 1 << 20

// Errors.
var (
	ErrNotFound    = errors.New("secret not found")
	ErrInvalidName = errors.New("secret names are lowercase letters, digits and _, starting with a letter")
	ErrInvalidType = errors.New("type must be file or value")
	ErrEmpty       = errors.New("the secret is empty")
	ErrTooLarge    = fmt.Errorf("secrets are limited to %d KiB", MaxSize/1024)
)

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// ValidName reports whether name is a valid secret name (same rules as param names).
func ValidName(name string) bool { return nameRe.MatchString(name) }

// Meta describes a stored secret without its value.
type Meta struct {
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	Size          int64      `json:"size"`
	ExpiresAt     *time.Time `json:"expires_at"`
	LoginCookie   string     `json:"login_cookie,omitempty"`
	CookieDomains []string   `json:"cookie_domains"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	UpdatedVia    string     `json:"updated_via"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	LastUsedJobID *int64     `json:"last_used_job_id"`
}

// Service stores and retrieves secrets.
type Service struct {
	st  *store.Store
	box *cipherBox
	now func() time.Time
}

// New returns a Service using the given 32-byte key.
func New(st *store.Store, key []byte) (*Service, error) {
	box, err := newCipherBox(key)
	if err != nil {
		return nil, err
	}
	return &Service{st: st, box: box, now: time.Now}, nil
}

// Put creates or replaces a secret. It returns warnings about the content
// (for example an expired login cookie); they don't prevent saving.
func (s *Service) Put(ctx context.Context, name, typ string, value []byte, via string) (Meta, []string, error) {
	if !ValidName(name) {
		return Meta{}, nil, ErrInvalidName
	}
	if typ != TypeFile && typ != TypeValue {
		return Meta{}, nil, ErrInvalidType
	}
	if typ == TypeValue {
		value = []byte(strings.TrimSpace(string(value)))
	}
	if len(strings.TrimSpace(string(value))) == 0 {
		return Meta{}, nil, ErrEmpty
	}
	if len(value) > MaxSize {
		return Meta{}, nil, ErrTooLarge
	}
	ct, err := s.box.seal(name, value)
	if err != nil {
		return Meta{}, nil, err
	}
	p := db.UpsertSecretParams{
		Name: name, Type: typ, Ciphertext: ct, Size: int64(len(value)),
		CreatedAt: s.now().UnixMilli(), UpdatedAt: s.now().UnixMilli(), UpdatedVia: via,
	}
	var warnings []string
	if typ == TypeFile && looksLikeCookies(value) {
		info := AnalyzeCookies(string(value), s.now())
		warnings = info.Warnings
		p.LoginCookie = info.LoginCookie
		p.CookieDomains = strings.Join(info.Domains, ",")
		if info.ExpiresAt != nil {
			ms := info.ExpiresAt.UnixMilli()
			p.ExpiresAt = &ms
		}
	}
	if err := s.st.UpsertSecret(ctx, p); err != nil {
		return Meta{}, nil, err
	}
	m, err := s.Meta(ctx, name)
	return m, warnings, err
}

// looksLikeCookies is true for files that are (or claim to be) cookies.txt.
func looksLikeCookies(b []byte) bool {
	s := string(b)
	return strings.Contains(s, "# Netscape HTTP Cookie File") || strings.Contains(s, "# HTTP Cookie File") ||
		len(ParseCookies(s)) > 0
}

// Meta returns a secret's metadata.
func (s *Service) Meta(ctx context.Context, name string) (Meta, error) {
	row, err := s.st.GetSecret(ctx, name)
	if store.IsNotFound(err) {
		return Meta{}, ErrNotFound
	}
	if err != nil {
		return Meta{}, err
	}
	return rowMeta(row), nil
}

// Value returns a secret's metadata and decrypted value.
func (s *Service) Value(ctx context.Context, name string) (Meta, []byte, error) {
	row, err := s.st.GetSecret(ctx, name)
	if store.IsNotFound(err) {
		return Meta{}, nil, ErrNotFound
	}
	if err != nil {
		return Meta{}, nil, err
	}
	pt, err := s.box.open(name, row.Ciphertext)
	if err != nil {
		return Meta{}, nil, err
	}
	return rowMeta(row), pt, nil
}

// List returns all stored secrets, without values.
func (s *Service) List(ctx context.Context) ([]Meta, error) {
	rows, err := s.st.ListSecrets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Meta, 0, len(rows))
	for _, r := range rows {
		out = append(out, toMeta(r))
	}
	return out, nil
}

// Exists reports whether a secret is stored (jobs.SecretChecker).
func (s *Service) Exists(ctx context.Context, name string) (bool, error) {
	n, err := s.st.SecretExists(ctx, name)
	return n > 0, err
}

// Delete removes a secret.
func (s *Service) Delete(ctx context.Context, name string) (bool, error) {
	n, err := s.st.DeleteSecret(ctx, name)
	return n > 0, err
}

// Touch records that a job used the secret.
func (s *Service) Touch(ctx context.Context, name string, jobID int64) error {
	return s.st.TouchSecret(ctx, db.TouchSecretParams{LastUsedAt: ptr(s.now().UnixMilli()), LastUsedJobID: &jobID, Name: name})
}

func ptr[T any](v T) *T { return &v }

func msTime(ms *int64) *time.Time {
	if ms == nil {
		return nil
	}
	t := time.UnixMilli(*ms).UTC()
	return &t
}

func rowMeta(r db.Secret) Meta {
	return toMeta(db.ListSecretsRow{
		Name: r.Name, Type: r.Type, Size: r.Size, ExpiresAt: r.ExpiresAt, LoginCookie: r.LoginCookie,
		CookieDomains: r.CookieDomains, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, UpdatedVia: r.UpdatedVia,
		LastUsedAt: r.LastUsedAt, LastUsedJobID: r.LastUsedJobID,
	})
}

func toMeta(r db.ListSecretsRow) Meta {
	m := Meta{
		Name: r.Name, Type: r.Type, Size: r.Size, ExpiresAt: msTime(r.ExpiresAt), LoginCookie: r.LoginCookie,
		CookieDomains: []string{}, CreatedAt: time.UnixMilli(r.CreatedAt).UTC(), UpdatedAt: time.UnixMilli(r.UpdatedAt).UTC(),
		UpdatedVia: r.UpdatedVia, LastUsedAt: msTime(r.LastUsedAt), LastUsedJobID: r.LastUsedJobID,
	}
	if r.CookieDomains != "" {
		m.CookieDomains = strings.Split(r.CookieDomains, ",")
	}
	return m
}

// Status classifies a secret's login cookie expiry: "ok", "expiring" or "expired".
func (m Meta) Status(now time.Time) string {
	switch {
	case m.ExpiresAt == nil:
		return "ok"
	case !m.ExpiresAt.After(now):
		return "expired"
	case m.ExpiresAt.Sub(now) < ExpiryWarning:
		return "expiring"
	}
	return "ok"
}
