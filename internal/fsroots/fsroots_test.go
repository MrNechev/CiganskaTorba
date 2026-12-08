package fsroots

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// fixture:
//
//	tmp/outside/secret.txt
//	tmp/data/media/{a/b, link-in -> a, link-out -> ../../outside, dangling -> /nonexistent/x, abs-out -> tmp/outside}
//	tmp/data/linked -> tmp/real   (a root that is itself a symlink)
//	tmp/data/ro (read-only)
//	tmp/data/.hidden (ignored)
//	tmp/data/file.txt (not a root)
func fixture(t *testing.T) (*Roots, string) {
	t.Helper()
	tmp := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	data := filepath.Join(tmp, "data")
	must(os.MkdirAll(filepath.Join(tmp, "outside"), 0o755))
	must(os.WriteFile(filepath.Join(tmp, "outside", "secret.txt"), []byte("x"), 0o644))
	media := filepath.Join(data, "media")
	must(os.MkdirAll(filepath.Join(media, "a", "b"), 0o755))
	must(os.WriteFile(filepath.Join(media, "a", "f.jpg"), []byte("img"), 0o644))
	must(os.Symlink("a", filepath.Join(media, "link-in")))
	must(os.Symlink("../../outside", filepath.Join(media, "link-out")))
	must(os.Symlink("/nonexistent/x", filepath.Join(media, "dangling")))
	must(os.Symlink(filepath.Join(tmp, "outside"), filepath.Join(media, "abs-out")))
	must(os.MkdirAll(filepath.Join(tmp, "real", "sub"), 0o755))
	must(os.Symlink(filepath.Join(tmp, "real"), filepath.Join(data, "linked")))
	must(os.MkdirAll(filepath.Join(data, "ro", "x"), 0o755))
	must(os.Chmod(filepath.Join(data, "ro"), 0o555))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(data, "ro"), 0o755) })
	must(os.MkdirAll(filepath.Join(data, ".hidden"), 0o755))
	must(os.WriteFile(filepath.Join(data, "file.txt"), nil, 0o644))
	r, err := New(data)
	must(err)
	return r, tmp
}

func TestDiscovery(t *testing.T) {
	r, _ := fixture(t)
	var names []string
	for _, rt := range r.List() {
		names = append(names, rt.Name)
	}
	want := []string{"linked", "media", "ro"}
	if len(names) != len(want) {
		t.Fatalf("roots = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("roots = %v, want %v", names, want)
		}
	}
	if os.Geteuid() != 0 {
		ro, _ := r.Get("ro")
		if ro.Writable {
			t.Error("ro root reported writable")
		}
	}
	m, _ := r.Get("media")
	if !m.Writable {
		t.Error("media root not writable")
	}
}

func TestResolve(t *testing.T) {
	r, tmp := fixture(t)
	media := filepath.Join(tmp, "data", "media")
	if real, err := filepath.EvalSymlinks(media); err == nil {
		media = real
	}
	realDir, _ := filepath.EvalSymlinks(filepath.Join(tmp, "real"))

	cases := []struct {
		name, root, rel string
		want            string
		err             error
	}{
		{"root itself", "media", "", media, nil},
		{"dot", "media", ".", media, nil},
		{"slash", "media", "/", media, nil},
		{"child", "media", "a/b", filepath.Join(media, "a", "b"), nil},
		{"leading slash tolerated", "media", "/a/b", filepath.Join(media, "a", "b"), nil},
		{"trailing slash", "media", "a/b/", filepath.Join(media, "a", "b"), nil},
		{"inner dotdot stays inside", "media", "a/b/../b", filepath.Join(media, "a", "b"), nil},
		{"not yet existing", "media", "a/new/deeper", filepath.Join(media, "a", "new", "deeper"), nil},
		{"symlink inside root", "media", "link-in/b", filepath.Join(media, "a", "b"), nil},
		{"root that is a symlink", "linked", "sub", filepath.Join(realDir, "sub"), nil},
		{"dotdot escape", "media", "..", "", ErrEscape},
		{"dotdot escape deep", "media", "a/../../outside", "", ErrEscape},
		{"dotdot escape to sibling root", "media", "../ro", "", ErrEscape},
		{"backslash dotdot", "media", `a\..\..\outside`, "", ErrEscape},
		{"relative symlink escape", "media", "link-out", "", ErrEscape},
		{"relative symlink escape child", "media", "link-out/secret.txt", "", ErrEscape},
		{"absolute symlink escape", "media", "abs-out/secret.txt", "", ErrEscape},
		{"non-existing below escaping symlink", "media", "link-out/new/dir", "", ErrEscape},
		{"dangling symlink", "media", "dangling", "", ErrEscape},
		{"below dangling symlink", "media", "dangling/x", "", ErrEscape},
		{"nul byte", "media", "a\x00b", "", ErrInvalidPath},
		{"unknown root", "nope", "", "", ErrUnknownRoot},
		{"hidden dir is not a root", ".hidden", "", "", ErrUnknownRoot},
		{"root name traversal", "../outside", "", "", ErrUnknownRoot},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := r.Resolve(c.root, c.rel)
			if c.err != nil {
				if !errors.Is(err, c.err) {
					t.Fatalf("Resolve(%q,%q) err = %v, want %v (got path %q)", c.root, c.rel, err, c.err, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve(%q,%q): %v", c.root, c.rel, err)
			}
			if got != c.want {
				t.Fatalf("Resolve(%q,%q) = %q, want %q", c.root, c.rel, got, c.want)
			}
		})
	}
}

func TestResolveWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	r, _ := fixture(t)
	if _, err := r.ResolveWritable("ro", "x"); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("want ErrReadOnly, got %v", err)
	}
	if _, err := r.ResolveWritable("media", "a"); err != nil {
		t.Fatal(err)
	}
}

func TestRel(t *testing.T) {
	r, tmp := fixture(t)
	data := filepath.Join(tmp, "data")
	cases := []struct {
		in, root, rel string
		ok            bool
	}{
		{filepath.Join(data, "media", "a", "b"), "media", "a/b", true},
		{filepath.Join(data, "media"), "media", "", true},
		{"media/a", "media", "a", true},
		{filepath.Join(tmp, "real", "sub"), "linked", "sub", true},
		{filepath.Join(data, "media", "..", "..", "outside"), "", "", false},
		{"/etc/passwd", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		root, rel, err := r.Rel(c.in)
		if c.ok != (err == nil) || root != c.root || rel != c.rel {
			t.Errorf("Rel(%q) = %q,%q,%v; want %q,%q ok=%v", c.in, root, rel, err, c.root, c.rel, c.ok)
		}
	}
}

func TestBrowse(t *testing.T) {
	r, _ := fixture(t)
	l, err := r.Browse("media", "", false)
	if err != nil {
		t.Fatal(err)
	}
	// a, link-in (dir via symlink inside root); link-out/abs-out/dangling are skipped
	var names []string
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	if len(names) != 2 || names[0] != "a" || names[1] != "link-in" {
		t.Fatalf("entries = %v", names)
	}
	l, err = r.Browse("media", "a", true)
	if err != nil {
		t.Fatal(err)
	}
	if l.Files != 1 || len(l.Entries) != 2 || !l.Entries[0].Dir || l.Entries[1].Name != "f.jpg" || l.Entries[1].Size != 3 {
		t.Fatalf("listing = %+v", l)
	}
	if _, err := r.Browse("media", "link-out", false); !errors.Is(err, ErrEscape) {
		t.Fatalf("browse escape: %v", err)
	}
}

func TestMkdir(t *testing.T) {
	r, tmp := fixture(t)
	rel, err := r.Mkdir("media", "a", "new folder")
	if err != nil || rel != "a/new folder" {
		t.Fatalf("Mkdir = %q, %v", rel, err)
	}
	if st, err := os.Stat(filepath.Join(tmp, "data", "media", "a", "new folder")); err != nil || !st.IsDir() {
		t.Fatal("folder not created")
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, " lead", "nul\x00"} {
		if _, err := r.Mkdir("media", "a", bad); !errors.Is(err, ErrInvalidName) {
			t.Errorf("Mkdir(%q) err = %v", bad, err)
		}
	}
	if _, err := r.Mkdir("media", "link-out", "x"); !errors.Is(err, ErrEscape) {
		t.Errorf("Mkdir in escaping symlink: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "outside", "x")); err == nil {
		t.Fatal("created a folder outside the root")
	}
	if os.Geteuid() != 0 {
		if _, err := r.Mkdir("ro", "", "x"); !errors.Is(err, ErrReadOnly) {
			t.Errorf("Mkdir in ro root: %v", err)
		}
	}
}

func TestEnsureDir(t *testing.T) {
	r, tmp := fixture(t)
	abs, err := r.EnsureDir("media", "x/y/z")
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		t.Fatal("not created")
	}
	if _, err := r.EnsureDir("media", "link-out/new"); !errors.Is(err, ErrEscape) {
		t.Fatalf("EnsureDir escape: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "outside", "new")); err == nil {
		t.Fatal("created outside root")
	}
}

func TestCleanRel(t *testing.T) {
	for in, want := range map[string]string{"": "", "/": "", "a//b/": "a/b", "./a": "a", "a/./b": "a/b"} {
		got, err := CleanRel(in)
		if err != nil || got != want {
			t.Errorf("CleanRel(%q) = %q %v, want %q", in, got, err, want)
		}
	}
}
