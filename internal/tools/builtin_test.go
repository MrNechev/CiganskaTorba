package tools

import (
	"path/filepath"
	"testing"
)

// The built-in tools shipped in tools/builtin must load, and their library,
// resume and subdir rules must work on real downloader output.
func loadBuiltin(t *testing.T) *Registry {
	t.Helper()
	reg, err := NewRegistry(filepath.Join("..", "..", "tools", "builtin"), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range reg.List() {
		if !tool.Valid() {
			t.Errorf("built-in %s is invalid: %s", tool.Slug, tool.Error)
		}
	}
	return reg
}

func TestBuiltinInstagram(t *testing.T) {
	reg := loadBuiltin(t)
	for _, slug := range []string{"instagram-saved", "instagram-profile", "instagram-post"} {
		tool, ok := reg.Get(slug)
		if !ok {
			t.Fatalf("%s missing", slug)
		}
		m := tool.Manifest
		if m.LaneName() != "instagram" {
			t.Errorf("%s: lane %q", slug, m.LaneName())
		}
		lib := m.LibraryRules()
		// File names written by gallery-dl (legacy f-string) and yt-dlp.
		for name, want := range map[string]struct {
			id   string
			part int
		}{
			"Video by natgeo [DQx7abcDEF].mp4":         {"DQx7abcDEF", 1},
			"Photo by nat.geo_x [C-x_9AbcDe1] (3).jpg": {"C-x_9AbcDe1", 3},
		} {
			id, part, ok := lib.IdentifyFilename(name)
			if !ok || id != want.id || part != want.part {
				t.Errorf("%s: %q -> %q %d %v", slug, name, id, part, ok)
			}
		}
		if got := lib.ArchiveEntry(ArchiveGalleryDL, "DQx7abcDEF", 2); got != "instagramDQx7abcDEF_2" {
			t.Errorf("%s: archive entry %q", slug, got)
		}
	}

	for _, slug := range []string{"instagram-saved", "instagram-profile"} {
		tool, _ := reg.Get(slug)
		re := tool.Manifest.ResumeRegexp()
		line := "[instagram][info] Use '-o cursor=QVFDdF9zb21lX2N1cnNvcg==' to continue downloading from the current position"
		mm := re.FindStringSubmatch(line)
		if mm == nil || mm[re.SubexpIndex("token")] != "QVFDdF9zb21lX2N1cnNvcg==" || tool.Manifest.Resume.Param != "resume_cursor" {
			t.Errorf("%s: resume token from %q = %v", slug, line, mm)
		}
	}

	profile, _ := reg.Get("instagram-profile")
	for in, want := range map[string]string{
		"natgeo":  "natgeo",
		"@natgeo": "natgeo",
		" https://www.instagram.com/natgeo/?igsh=MWx0 ": "natgeo",
		"instagram.com/nat.geo_x":                       "nat.geo_x",
	} {
		if _, err := profile.Manifest.ValidateParams(map[string]any{"user": in}); err != nil {
			t.Errorf("profile param %q rejected: %v", in, err)
		}
		got, err := profile.Manifest.RenderSubdir(map[string]any{"user": in})
		if err != nil || got != want {
			t.Errorf("profile subdir(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestBuiltinReddit(t *testing.T) {
	reg := loadBuiltin(t)
	for _, slug := range []string{"reddit-saved", "reddit-post"} {
		tool, ok := reg.Get(slug)
		if !ok {
			t.Fatalf("%s missing", slug)
		}
		m := tool.Manifest
		if m.LaneName() != "reddit" {
			t.Errorf("%s: lane %q", slug, m.LaneName())
		}
		lib := m.LibraryRules()
		if lib.Platform() != "reddit" {
			t.Errorf("%s: platform %q", slug, lib.Platform())
		}
		// Names written by gallery-dl.json (see tools/test/test_gallery_dl_config.py).
		for name, want := range map[string]struct {
			id   string
			part int
		}{
			"Sunset over the lake [1h2k3jx].jpg":           {"1h2k3jx", 1},
			"Sunset over the lake [1h2k3jx] (3).png":       {"1h2k3jx", 3},
			"[OC] My cat [it's 3] [abc12].mp4":             {"abc12", 1},
			"Brackets [in] the [title] [1h2k3jx] (12).gif": {"1h2k3jx", 12},
		} {
			id, part, ok := lib.IdentifyFilename(name)
			if !ok || id != want.id || part != want.part {
				t.Errorf("%s: %q -> %q %d %v", slug, name, id, part, ok)
			}
		}
		for _, name := range []string{"abc123def456g.jpeg", "Some video [dQw4w9WgXcQ].mp4", "Photo by x [DQx7abcDEF].jpg"} {
			if id, _, ok := lib.IdentifyFilename(name); ok {
				t.Errorf("%s: %q recognised as %q", slug, name, id)
			}
		}
		if got := lib.ArchiveEntry(ArchiveGalleryDL, "1h2k3jx", 2); got != "reddit1h2k3jx_2" {
			t.Errorf("%s: archive entry %q", slug, got)
		}
	}

	post, _ := reg.Get("reddit-post")
	lib := post.Manifest.LibraryRules()
	for url, want := range map[string]string{
		"https://www.reddit.com/r/pics/comments/1h2k3jx/sunset_over_the_lake/": "1h2k3jx",
		"https://old.reddit.com/r/pics/comments/1h2k3jx/?utm_source=share":     "1h2k3jx",
		"https://www.reddit.com/comments/1h2k3jx":                              "1h2k3jx",
		"https://www.reddit.com/gallery/1h2k3jx":                               "1h2k3jx",
		"https://redd.it/1h2k3jx":                                              "1h2k3jx",
		"https://i.redd.it/abc123def456g.jpeg":                                 "",
		"https://www.reddit.com/r/pics/s/AbCdEfGhIj":                           "",
	} {
		got, _ := lib.IdentifyURL(url)
		if got != want {
			t.Errorf("url id of %q = %q, want %q", url, got, want)
		}
	}
	if _, err := post.Manifest.ValidateParams(map[string]any{"urls": "https://www.reddit.com/r/pics/s/AbCdEfGhIj"}); err != nil {
		t.Errorf("share link rejected: %v", err)
	}

	saved, _ := reg.Get("reddit-saved")
	for in, ok := range map[string]bool{"": true, "Some_User-1": true, " u/Some_User-1/ ": true, "/user/abc": true, "@abc": true, "a/../b": false, "ab": false} {
		params := map[string]any{}
		if in != "" {
			params["username"] = in
		}
		if _, err := saved.Manifest.ValidateParams(params); (err == nil) != ok {
			t.Errorf("username %q: err %v, want ok=%v", in, err, ok)
		}
	}
}
