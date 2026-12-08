package toolbox

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOverlay(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "toolbox-overlay")
	tb := &Toolbox{Dir: dir}
	if tb.Active() || tb.Env([]string{"PATH=/usr/bin"}) != nil {
		t.Fatal("no overlay yet")
	}
	meta := filepath.Join(dir, "gallery_dl-1.99.0.dist-info")
	if err := os.MkdirAll(meta, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(meta, "METADATA"), []byte("Metadata-Version: 2.1\nName: gallery_dl\nVersion: 1.99.0\n\nVersion: not-this\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !tb.Active() {
		t.Fatal("overlay not detected")
	}
	env := tb.Env([]string{"PATH=/usr/bin:/bin", "PYTHONPATH=/x"})
	if !slices.Contains(env, "PATH="+dir+"/bin:/usr/bin:/bin") || !slices.Contains(env, "PYTHONPATH="+dir+":/x") {
		t.Errorf("env %v", env)
	}
	info := tb.Info(context.Background())
	var gdl Package
	for _, p := range info.Packages {
		if p.Name == "gallery-dl" {
			gdl = p
		}
	}
	if !info.Overlay || gdl.Overlay != "1.99.0" || gdl.Active != "1.99.0" {
		t.Errorf("info %+v", info)
	}
	if err := tb.Reset(); err != nil || tb.Active() {
		t.Errorf("reset: %v", err)
	}
	if err := (&Toolbox{Dir: t.TempDir()}).Reset(); err == nil {
		t.Error("reset of an unexpected path allowed")
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		c    int
		ok   bool
	}{
		{"2026.12.06", "2026.12.06", 0, true},
		{"2026.12.07.232651dev", "2026.12.06", 1, true},
		{"2026.12.07.232651.dev0", "2026.12.07", 1, true},
		{"2026.1.5", "2026.01.05", 0, true},
		{"1.32.9", "1.32.22", -1, true},
		{"1.33.0", "1.32.22", 1, true},
		{"", "1.0", 0, false},
		{"abc", "1.0", 0, false},
	}
	for _, tc := range cases {
		c, ok := CompareVersions(tc.a, tc.b)
		if c != tc.c || ok != tc.ok {
			t.Errorf("CompareVersions(%q, %q) = %d, %v; want %d, %v", tc.a, tc.b, c, ok, tc.c, tc.ok)
		}
	}
}

func TestOutdated(t *testing.T) {
	image := map[string]string{"yt-dlp": "2026.12.06", "gallery-dl": "1.32.22"}
	cases := []struct {
		name    string
		overlay map[string]string
		want    bool
	}{
		{"same versions", map[string]string{"yt-dlp": "2026.12.06", "gallery-dl": "1.32.22"}, true},
		{"older", map[string]string{"yt-dlp": "2026.11.01", "gallery-dl": "1.32.20"}, true},
		{"one newer", map[string]string{"yt-dlp": "2026.12.07.1dev", "gallery-dl": "1.32.22"}, false},
		{"unreadable", map[string]string{"yt-dlp": "weird"}, false},
		{"empty overlay", map[string]string{}, false},
	}
	for _, tc := range cases {
		if got := outdated(image, tc.overlay); got != tc.want {
			t.Errorf("%s: outdated = %v, want %v", tc.name, got, tc.want)
		}
	}
	if outdated(map[string]string{}, map[string]string{"yt-dlp": "2026.12.06"}) {
		t.Error("unknown image versions must keep the overlay")
	}
}
