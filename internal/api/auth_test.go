package api

import (
	"net/http"
	"testing"
)

func TestLoginFlow(t *testing.T) {
	e := newTestEnv(t)
	if resp, _ := e.do("GET", "/auth/me", nil); resp.StatusCode != 401 {
		t.Fatalf("me before login: %d", resp.StatusCode)
	}
	if resp, _ := e.do("GET", "/roots", nil); resp.StatusCode != 401 {
		t.Fatalf("roots before login: %d", resp.StatusCode)
	}
	resp, _ := e.do("POST", "/auth/login", map[string]string{"username": "admin", "password": "wrong"})
	if resp.StatusCode != 401 {
		t.Fatalf("bad login: %d", resp.StatusCode)
	}
	resp, _ = e.do("POST", "/auth/login", map[string]string{"username": "Admin", "password": "pw"})
	if resp.StatusCode != 401 {
		t.Fatalf("wrong username accepted: %d", resp.StatusCode)
	}
	resp, _ = e.do("POST", "/auth/login", map[string]string{"username": "admin", "password": "pw"})
	if resp.StatusCode != 200 {
		t.Fatalf("login: %d", resp.StatusCode)
	}
	var c *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == SessionCookie {
			c = ck
		}
	}
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Secure {
		t.Fatalf("cookie attributes: %+v", c)
	}
	resp, body := e.do("GET", "/auth/me", nil)
	if resp.StatusCode != 200 || body["username"] != "admin" {
		t.Fatalf("me: %d %v", resp.StatusCode, body)
	}
	resp, _ = e.do("POST", "/auth/logout", nil)
	if resp.StatusCode != 204 {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	if resp, _ := e.do("GET", "/auth/me", nil); resp.StatusCode != 401 {
		t.Fatalf("me after logout: %d", resp.StatusCode)
	}
}

func TestLoginWithHash(t *testing.T) {
	e := newTestEnv(t)
	h, _ := hashForTest("hunter2")
	e.cfg.Password, e.cfg.PasswordHash = "", h
	if resp, _ := e.do("POST", "/auth/login", map[string]string{"username": "admin", "password": "hunter2"}); resp.StatusCode != 200 {
		t.Fatalf("hash login: %d", resp.StatusCode)
	}
}

func TestLoginRateLimit(t *testing.T) {
	e := newTestEnv(t)
	for i := range 5 {
		resp, _ := e.do("POST", "/auth/login", map[string]string{"username": "admin", "password": "x"})
		if resp.StatusCode != 401 {
			t.Fatalf("attempt %d: %d", i, resp.StatusCode)
		}
	}
	// 6th failure is recorded, then the next attempt has to wait.
	resp, _ := e.do("POST", "/auth/login", map[string]string{"username": "admin", "password": "x"})
	if resp.StatusCode != 401 && resp.StatusCode != 429 {
		t.Fatalf("6th: %d", resp.StatusCode)
	}
	resp, _ = e.do("POST", "/auth/login", map[string]string{"username": "admin", "password": "pw"})
	if resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After even for the right password, got %d", resp.StatusCode)
	}
}

func TestCSRF(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	// Cross-site browser request.
	resp, _ := e.doHdr("POST", "/fs/mkdir", map[string]string{"root": "media", "name": "x"},
		map[string]string{"Sec-Fetch-Site": "cross-site"})
	if resp.StatusCode != 403 {
		t.Fatalf("cross-site: %d", resp.StatusCode)
	}
	// Foreign Origin.
	resp, _ = e.doHdr("POST", "/fs/mkdir", map[string]string{"root": "media", "name": "x"},
		map[string]string{"Origin": "https://evil.example"})
	if resp.StatusCode != 403 {
		t.Fatalf("foreign origin: %d", resp.StatusCode)
	}
	// Cookie but neither header: rejected (browsers always send one).
	resp, _ = e.doHdr("POST", "/fs/mkdir", map[string]string{"root": "media", "name": "x"}, nil)
	if resp.StatusCode != 403 {
		t.Fatalf("no headers: %d", resp.StatusCode)
	}
	// Same-origin.
	resp, _ = e.doHdr("POST", "/fs/mkdir", map[string]string{"root": "media", "name": "x"},
		map[string]string{"Sec-Fetch-Site": "same-origin"})
	if resp.StatusCode != 201 {
		t.Fatalf("same-origin: %d", resp.StatusCode)
	}
	// GET without headers is fine.
	if resp, _ := e.doHdr("GET", "/roots", nil, nil); resp.StatusCode != 200 {
		t.Fatalf("GET: %d", resp.StatusCode)
	}
}

func TestTrustedOrigin(t *testing.T) {
	e := newTestEnv(t)
	e.cfg.TrustedOrigins = []string{"https://box.tailnet.ts.net"}
	e.api = New(e.api.Deps) // rebuild with the trusted origin
	e.srv.Config.Handler = http.StripPrefix("/api/v1", e.api)
	e.login()
	resp, _ := e.doHdr("POST", "/fs/mkdir", map[string]string{"root": "media", "name": "y"},
		map[string]string{"Origin": "https://box.tailnet.ts.net"})
	if resp.StatusCode != 201 {
		t.Fatalf("trusted origin: %d", resp.StatusCode)
	}
}
