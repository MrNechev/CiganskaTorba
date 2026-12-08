package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPA(t *testing.T) {
	files := fstest.MapFS{
		"index.html":                  {Data: []byte("<html>app</html>")},
		"_app/immutable/entry/app.js": {Data: []byte("js")},
		"robots.txt":                  {Data: []byte("robots")},
	}
	h, err := Handler(Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Web: files})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path, body, cache string
		code              int
	}{
		{"/", "app", "no-cache", 200},
		{"/jobs/12", "app", "no-cache", 200},
		{"/_app/immutable/entry/app.js", "js", "immutable", 200},
		{"/_app/immutable/missing.js", "", "", 404},
		{"/favicon.png", "", "", 404},
		{"/robots.txt", "robots", "no-cache", 200},
		{"/healthz", "ok", "", 200},
		{"/api/nope", "not found", "", 404},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.body) || !strings.Contains(rec.Header().Get("Cache-Control"), c.cache) {
			t.Errorf("%s: %d %q cache=%q", c.path, rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("missing security headers")
	}
}
