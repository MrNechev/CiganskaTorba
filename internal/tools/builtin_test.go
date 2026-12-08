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
