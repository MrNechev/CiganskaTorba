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
