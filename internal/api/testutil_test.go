package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/auth"
	"github.com/MrNechev/CiganskaTorba/internal/config"
	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/store"
)

type testEnv struct {
	t      *testing.T
	srv    *httptest.Server
	client *http.Client
	cfg    *config.Config
	st     *store.Store
	api    *API
	data   string
}

func newTestEnv(t *testing.T, ext ...func(*API)) *testEnv {
	t.Helper()
	tmp := t.TempDir()
	data := filepath.Join(tmp, "data")
	if err := os.MkdirAll(filepath.Join(data, "media", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Username: "admin", Password: "pw", SessionTTL: time.Hour, CookieSecure: config.CookieSecureAuto,
		ConfigDir: filepath.Join(tmp, "config"), DataDir: data, WorkDir: filepath.Join(tmp, "work"),
		MaxConcurrentJobs: 2,
	}
	st, err := store.Open(context.Background(), filepath.Join(tmp, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	roots, err := fsroots.New(data)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Deps{Config: cfg, Logger: logger, Store: st, Auth: auth.New(cfg, st, logger), Roots: roots, Version: "test", Ext: ext})
	srv := httptest.NewServer(http.StripPrefix("/api/v1", a))
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &testEnv{t: t, srv: srv, client: &http.Client{Jar: jar}, cfg: cfg, st: st, api: a, data: data}
}

// do sends a request like a same-origin browser would (Origin header set).
func (e *testEnv) do(method, path string, body any) (*http.Response, map[string]any) {
	return e.doHdr(method, path, body, map[string]string{"Origin": e.srv.URL})
}

func (e *testEnv) doHdr(method, path string, body any, hdr map[string]string) (*http.Response, map[string]any) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		if s, ok := body.(string); ok {
			rd = strings.NewReader(s)
		} else {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
	}
	req, err := http.NewRequestWithContext(context.Background(), method, e.srv.URL+"/api/v1"+path, rd)
	if err != nil {
		e.t.Fatal(err)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if len(raw) > 0 && raw[0] == '{' {
		_ = json.Unmarshal(raw, &out)
	} else if len(raw) > 0 {
		out = map[string]any{"_raw": string(raw)}
	}
	return resp, out
}

func (e *testEnv) login() {
	e.t.Helper()
	resp, body := e.do("POST", "/auth/login", map[string]string{"username": "admin", "password": "pw"})
	if resp.StatusCode != 200 {
		e.t.Fatalf("login: %d %v", resp.StatusCode, body)
	}
}
