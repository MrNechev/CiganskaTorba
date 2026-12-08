package secrets

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

func testKey() []byte { return []byte("0123456789abcdef0123456789abcdef") }

func newService(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "ct.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s, err := New(st, testKey())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func cookiesTxt(sessionExpiry int64) string {
	return "# Netscape HTTP Cookie File\n" +
		".instagram.com\tTRUE\t/\tTRUE\t1900000000\tcsrftoken\tCSRFabcdef123456\n" +
		"#HttpOnly_.instagram.com\tTRUE\t/\tTRUE\t" + strconv.FormatInt(sessionExpiry, 10) + "\tsessionid\t1234567%3AsessSECRETvalue%3A27\n" +
		".instagram.com\tTRUE\t/\tTRUE\t0\tig_nrcb\t1\n"
}

func TestLoadKeyGeneratesAndReuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "secret.key")
	k1, err := LoadKey("", path)
	if err != nil || len(k1) != KeySize {
		t.Fatalf("generate: %v %d", err, len(k1))
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode: %v %v", err, st.Mode())
	}
	k2, err := LoadKey("", path)
	if err != nil || hex.EncodeToString(k1) != hex.EncodeToString(k2) {
		t.Fatal("key not reused")
	}
	if err := os.WriteFile(path, []byte("garbage\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKey("", path); err == nil {
		t.Fatal("corrupt key file accepted")
	}
}

func TestLoadKeyConfigured(t *testing.T) {
	hexKey := strings.Repeat("ab", 32)
	k, _ := LoadKey(hexKey, "/nonexistent")
	if hex.EncodeToString(k) != hexKey {
		t.Fatal("hex key not used verbatim")
	}
	p1, _ := LoadKey("correct horse battery staple", "/nonexistent")
	p2, _ := LoadKey("correct horse battery staple", "/nonexistent")
	p3, _ := LoadKey("another passphrase", "/nonexistent")
	if len(p1) != KeySize || string(p1) != string(p2) || string(p1) == string(p3) {
		t.Fatal("passphrase derivation is not deterministic/distinct")
	}
}

func TestCipherBindsName(t *testing.T) {
	box, _ := newCipherBox(testKey())
	ct, err := box.seal("a", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if pt, err := box.open("a", ct); err != nil || string(pt) != "hello" {
		t.Fatalf("open: %q %v", pt, err)
	}
	if _, err := box.open("b", ct); !errors.Is(err, ErrDecrypt) {
		t.Fatal("ciphertext opened under another name")
	}
	other, _ := newCipherBox([]byte("ffffffffffffffffffffffffffffffff"))
	if _, err := other.open("a", ct); !errors.Is(err, ErrDecrypt) {
		t.Fatal("ciphertext opened with another key")
	}
}

func TestPutValueListDelete(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	exp := time.Now().Add(200 * 24 * time.Hour).Unix()
	m, warns, err := s.Put(ctx, "instagram_cookies", TypeFile, []byte(cookiesTxt(exp)), "ui")
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Errorf("unexpected warnings %v", warns)
	}
	if m.LoginCookie != "sessionid" || m.ExpiresAt == nil || m.ExpiresAt.Unix() != exp || !slices.Equal(m.CookieDomains, []string{"instagram.com"}) {
		t.Errorf("meta = %+v", m)
	}
	// The value is encrypted at rest.
	row, _ := s.st.GetSecret(ctx, "instagram_cookies")
	if strings.Contains(string(row.Ciphertext), "sessSECRETvalue") {
		t.Fatal("secret stored in plaintext")
	}
	_, val, err := s.Value(ctx, "instagram_cookies")
	if err != nil || !strings.Contains(string(val), "sessSECRETvalue") {
		t.Fatalf("value: %v", err)
	}
	if ok, _ := s.Exists(ctx, "instagram_cookies"); !ok {
		t.Fatal("Exists = false")
	}
	if _, _, err := s.Put(ctx, "api_key", TypeValue, []byte("  k3y-value \n"), "token:laptop"); err != nil {
		t.Fatal(err)
	}
	_, v, _ := s.Value(ctx, "api_key")
	if string(v) != "k3y-value" {
		t.Errorf("value secret not trimmed: %q", v)
	}
	list, _ := s.List(ctx)
	if len(list) != 2 || list[0].Name != "api_key" || list[0].UpdatedVia != "token:laptop" {
		t.Errorf("list = %+v", list)
	}
	if ok, _ := s.Delete(ctx, "api_key"); !ok {
		t.Fatal("delete failed")
	}
	if _, _, err := s.Value(ctx, "api_key"); !errors.Is(err, ErrNotFound) {
		t.Fatal("deleted secret still readable")
	}
}

func TestPutRejects(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	cases := map[string]struct {
		name, typ, val string
		want           error
	}{
		"bad name":  {"Bad-Name", TypeFile, "x", ErrInvalidName},
		"bad type":  {"ok", "blob", "x", ErrInvalidType},
		"empty":     {"ok", TypeValue, "  \n", ErrEmpty},
		"too large": {"ok", TypeFile, strings.Repeat("x", MaxSize+1), ErrTooLarge},
	}
	for n, c := range cases {
		if _, _, err := s.Put(ctx, c.name, c.typ, []byte(c.val), "ui"); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", n, err, c.want)
		}
	}
}

func TestAnalyzeCookies(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	expired := AnalyzeCookies(cookiesTxt(now.Add(-time.Hour).Unix()), now)
	if len(expired.Warnings) != 1 || !strings.Contains(expired.Warnings[0], "expired") {
		t.Errorf("expired warnings = %v", expired.Warnings)
	}
	soon := AnalyzeCookies(cookiesTxt(now.Add(48*time.Hour).Unix()), now)
	if len(soon.Warnings) != 1 || !strings.Contains(soon.Warnings[0], "expires on 2026-12-10") {
		t.Errorf("expiring warnings = %v", soon.Warnings)
	}
	noLogin := AnalyzeCookies(".instagram.com\tTRUE\t/\tTRUE\t1900000000\tcsrftoken\tx\n", now)
	if len(noLogin.Warnings) != 1 || !strings.Contains(noLogin.Warnings[0], "no sessionid cookie") {
		t.Errorf("no-login warnings = %v", noLogin.Warnings)
	}
	junk := AnalyzeCookies("not a cookie file", now)
	if junk.Count != 0 || len(junk.Warnings) != 1 {
		t.Errorf("junk = %+v", junk)
	}
	other := AnalyzeCookies("www.example.org\tFALSE\t/\tFALSE\t0\ta\tb\n", now)
	if len(other.Warnings) != 0 || other.LoginCookie != "" || !slices.Equal(other.Domains, []string{"example.org"}) {
		t.Errorf("unknown site = %+v", other)
	}
}

func TestMasks(t *testing.T) {
	m := masksFor(TypeFile, []byte(cookiesTxt(1900000000)))
	if !slices.Contains(m, "1234567%3AsessSECRETvalue%3A27") || !slices.Contains(m, "CSRFabcdef123456") || slices.Contains(m, "1") {
		t.Errorf("cookie masks = %v", m)
	}
	if m := masksFor(TypeValue, []byte("abc")); m != nil {
		t.Errorf("short value masked: %v", m)
	}
	if m := masksFor(TypeFile, []byte("{\n  \"key\": \"very-secret-api-key\"\n}\n")); !slices.Contains(m, `"key": "very-secret-api-key"`) {
		t.Errorf("generic file masks = %v", m)
	}
}

func TestHook(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	if _, _, err := s.Put(ctx, "instagram_cookies", TypeFile, []byte(cookiesTxt(1900000000)), "ui"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Put(ctx, "token", TypeValue, []byte("tok-123456"), "ui"); err != nil {
		t.Fatal(err)
	}
	mk := func(specs ...tools.SecretSpec) *runner.Exec {
		return &runner.Exec{
			Job:     db.Job{ID: 7},
			Tool:    &tools.Tool{Slug: "t", Manifest: &tools.Manifest{Secrets: specs}},
			WorkDir: t.TempDir(),
			Log:     func(string, ...any) {},
		}
	}
	h := &Hook{Secrets: s}

	e := mk(tools.SecretSpec{Name: "instagram_cookies", Type: TypeFile, Required: true},
		tools.SecretSpec{Name: "token", Type: TypeValue},
		tools.SecretSpec{Name: "optional_missing", Type: TypeFile})
	if err := h.Prepare(ctx, e); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.WorkDir, "secrets", "instagram_cookies")
	if !slices.Contains(e.Env, "CT_SECRET_INSTAGRAM_COOKIES="+path) || !slices.Contains(e.Env, "CT_SECRET_TOKEN=tok-123456") {
		t.Errorf("env = %v", e.Env)
	}
	for _, env := range e.Env {
		if strings.HasPrefix(env, "CT_SECRET_OPTIONAL_MISSING") {
			t.Error("missing optional secret exported")
		}
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("secret file: %v %v", err, st)
	}
	if !slices.Contains(e.Masks, "tok-123456") || !slices.Contains(e.Masks, "1234567%3AsessSECRETvalue%3A27") {
		t.Errorf("masks = %v", e.Masks)
	}
	meta, _ := s.Meta(ctx, "instagram_cookies")
	if meta.LastUsedJobID == nil || *meta.LastUsedJobID != 7 || meta.LastUsedAt == nil {
		t.Errorf("last used not recorded: %+v", meta)
	}
	h.Finish(ctx, e, runner.Result{})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("secret file left behind")
	}

	if err := h.Prepare(ctx, mk(tools.SecretSpec{Name: "nope", Type: TypeFile, Required: true})); err == nil || !strings.Contains(err.Error(), "not set") {
		t.Errorf("required missing: %v", err)
	}
	if err := h.Prepare(ctx, mk(tools.SecretSpec{Name: "token", Type: TypeFile})); err == nil || !strings.Contains(err.Error(), "stored as value") {
		t.Errorf("type mismatch: %v", err)
	}
}
