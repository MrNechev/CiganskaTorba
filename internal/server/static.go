package server

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"time"
)

const placeholderPage = `<!doctype html><html><head><meta charset="utf-8"><title>CiganskaTorba</title></head>
<body style="font-family:sans-serif;background:#0b0d12;color:#e5e7eb;padding:2rem">
<h1>CiganskaTorba</h1><p>The web UI has not been built into this binary. Run <code>make web</code> and rebuild.</p>
</body></html>`

// spaHandler serves the embedded single-page app. Unknown paths fall back to
// index.html so that client-side routes work on reload.
func spaHandler(files fs.FS) http.Handler {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		index = []byte(placeholderPage)
	}
	fileServer := http.FileServerFS(files)
	modTime := time.Now()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p != "" && p != "index.html" {
			if st, err := fs.Stat(files, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "_app/immutable/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}
				fileServer.ServeHTTP(w, r)
				return
			} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			// Missing asset with an extension: real 404 instead of the app shell.
			if strings.HasPrefix(p, "_app/") || path.Ext(p) != "" {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", modTime, strings.NewReader(string(index)))
	})
}

// devProxy forwards UI requests to the Vite dev server (make dev).
func devProxy(target string) (http.Handler, error) {
	u, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	p := httputil.NewSingleHostReverseProxy(u)
	p.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "vite dev server unreachable: "+err.Error())
	}
	return p, nil
}
