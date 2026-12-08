package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MrNechev/CiganskaTorba/internal/auth"
)

func hashForTest(pw string) (string, error) { return auth.HashPassword(pw) }

func TestRootsAndBrowse(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	resp, body := e.do("GET", "/roots", nil)
	if resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	roots := body["roots"].([]any)
	if len(roots) != 1 || roots[0].(map[string]any)["name"] != "media" {
		t.Fatalf("roots: %v", roots)
	}
	resp, body = e.do("GET", "/fs/browse?root=media&rel=", nil)
	if resp.StatusCode != 200 || len(body["entries"].([]any)) != 1 {
		t.Fatalf("browse: %d %v", resp.StatusCode, body)
	}
	for _, rel := range []string{"..", "../..", "sub/../../x", "/../x"} {
		resp, _ = e.do("GET", "/fs/browse?root=media&rel="+rel, nil)
		if resp.StatusCode != 400 {
			t.Errorf("browse escape %q: %d", rel, resp.StatusCode)
		}
	}
	if err := os.Symlink("/etc", filepath.Join(e.data, "media", "etc")); err != nil {
		t.Fatal(err)
	}
	if resp, _ = e.do("GET", "/fs/browse?root=media&rel=etc", nil); resp.StatusCode != 400 {
		t.Errorf("symlink escape: %d", resp.StatusCode)
	}
	if resp, _ = e.do("GET", "/fs/browse?root=nope", nil); resp.StatusCode != 404 {
		t.Errorf("unknown root: %d", resp.StatusCode)
	}
	if resp, _ = e.do("GET", "/fs/browse?root=media&rel=missing", nil); resp.StatusCode != 404 {
		t.Errorf("missing dir: %d", resp.StatusCode)
	}
}

func TestMkdirAndResolve(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	resp, body := e.do("POST", "/fs/mkdir", map[string]string{"root": "media", "rel": "sub", "name": "new"})
	if resp.StatusCode != 201 || body["rel"] != "sub/new" {
		t.Fatalf("mkdir: %d %v", resp.StatusCode, body)
	}
	if resp, _ = e.do("POST", "/fs/mkdir", map[string]string{"root": "media", "rel": "sub", "name": "new"}); resp.StatusCode != 409 {
		t.Fatalf("mkdir twice: %d", resp.StatusCode)
	}
	if resp, _ = e.do("POST", "/fs/mkdir", map[string]string{"root": "media", "rel": "..", "name": "x"}); resp.StatusCode != 400 {
		t.Fatalf("mkdir escape: %d", resp.StatusCode)
	}
	if resp, _ = e.do("POST", "/fs/mkdir", map[string]string{"root": "media", "name": "../x"}); resp.StatusCode != 400 {
		t.Fatalf("mkdir bad name: %d", resp.StatusCode)
	}
	resp, body = e.do("POST", "/fs/resolve", map[string]string{"path": filepath.Join(e.data, "media", "sub", "new")})
	if resp.StatusCode != 200 || body["root"] != "media" || body["rel"] != "sub/new" {
		t.Fatalf("resolve: %d %v", resp.StatusCode, body)
	}
	if resp, _ = e.do("POST", "/fs/resolve", map[string]string{"path": "/etc"}); resp.StatusCode != 400 {
		t.Fatalf("resolve outside: %d", resp.StatusCode)
	}
}

func TestBookmarks(t *testing.T) {
	e := newTestEnv(t)
	e.login()
	resp, body := e.do("POST", "/bookmarks", map[string]string{"root": "media", "rel": "sub"})
	if resp.StatusCode != 201 || body["label"] != "sub" {
		t.Fatalf("create: %d %v", resp.StatusCode, body)
	}
	if resp, _ := e.do("POST", "/bookmarks", map[string]string{"root": "media", "rel": "../x"}); resp.StatusCode != 400 {
		t.Fatalf("escape bookmark: %d", resp.StatusCode)
	}
	resp, _ = e.do("DELETE", "/bookmarks/1", nil)
	if resp.StatusCode != 204 {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	if resp, _ = e.do("DELETE", "/bookmarks/1", nil); resp.StatusCode != 404 {
		t.Fatalf("delete twice: %d", resp.StatusCode)
	}
}
