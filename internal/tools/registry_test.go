package tools

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTool(t *testing.T, dir, slug, manifest, script string, mode os.FileMode) {
	t.Helper()
	d := filepath.Join(dir, slug)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if manifest != "" {
		if err := os.WriteFile(filepath.Join(d, ManifestFile), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if script != "" {
		if err := os.WriteFile(filepath.Join(d, "run.sh"), []byte(script), mode); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRegistry(t *testing.T) {
	builtin, user := t.TempDir(), t.TempDir()
	ok := "schema: 1\nslug: %s\ntitle: %s\nentrypoint: run.sh\n"
	writeTool(t, builtin, "alpha", strings.ReplaceAll(strings.Replace(ok, "%s", "alpha", 1), "%s", "Alpha"), "#!/bin/sh\n", 0o755)
	writeTool(t, builtin, "noexec", strings.ReplaceAll(strings.Replace(ok, "%s", "noexec", 1), "%s", "No exec"), "#!/bin/sh\n", 0o644)
	writeTool(t, user, "alpha", strings.ReplaceAll(strings.Replace(ok, "%s", "alpha", 1), "%s", "Dup"), "#!/bin/sh\n", 0o755)
	writeTool(t, user, "mismatch", strings.ReplaceAll(strings.Replace(ok, "%s", "other", 1), "%s", "M"), "#!/bin/sh\n", 0o755)
	writeTool(t, user, "broken", "schema: 1\nslug: [", "", 0)
	writeTool(t, user, "nomanifest", "", "#!/bin/sh\n", 0o755)

	r, err := NewRegistry(builtin, user)
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := r.Get("alpha"); !a.Valid() || !a.Builtin || a.Hash == "" {
		t.Fatalf("alpha: %+v", a)
	}
	for slug, want := range map[string]string{
		"noexec":                       "not executable",
		"alpha@" + filepath.Base(user): "already used",
		"mismatch":                     "must match the folder name",
		"broken":                       "invalid YAML",
		"nomanifest":                   "cannot read",
	} {
		tl, found := r.Get(slug)
		if !found || !strings.Contains(tl.Error, want) {
			t.Errorf("%s: found=%v err=%v", slug, found, tl)
		}
	}
	if len(r.List()) != 6 {
		t.Errorf("list: %d", len(r.List()))
	}
}

func TestImport(t *testing.T) {
	r, err := NewRegistry("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	script := `#!/usr/bin/env bash
# shellcheck disable=SC2034
# exif-redate - set EXIF dates from file names so Immich sorts them right.
#
# Usage: exif-redate [--dry-run] <files...>
set -euo pipefail
echo "$@"
`
	tl, err := r.Import(ImportRequest{Name: "EXIF re-date", Script: script})
	if err != nil {
		t.Fatal(err)
	}
	if tl.Slug != "exif-re-date" || !tl.Valid() {
		t.Fatalf("tool: %+v", tl)
	}
	m := tl.Manifest
	if m.Description != "Set EXIF dates from file names so Immich sorts them right." {
		t.Errorf("description: %q", m.Description)
	}
	if !strings.Contains(m.Help, "Usage: exif-redate") || strings.Contains(m.Help, "shellcheck") {
		t.Errorf("help: %q", m.Help)
	}
	if len(m.Params) != 1 || m.Params[0].Type != TypeArgs || m.Output == nil || m.Output.Required {
		t.Errorf("generated manifest: %+v", m)
	}
	st, _ := os.Stat(tl.EntrypointPath())
	if st.Mode()&0o111 == 0 {
		t.Error("run.sh not executable")
	}
	// same name again -> unique slug
	t2, err := r.Import(ImportRequest{Name: "EXIF re-date", Script: "#!/bin/sh\necho hi"})
	if err != nil || t2.Slug != "exif-re-date-2" || t2.Manifest.Description != "Imported script." {
		t.Fatalf("second import: %+v %v", t2, err)
	}
	if _, err := r.Import(ImportRequest{Name: "x", Script: "echo no shebang"}); err != ErrNoShebang {
		t.Errorf("no shebang: %v", err)
	}
	// save manifest + delete
	data, _ := os.ReadFile(filepath.Join(tl.Dir, ManifestFile))
	newData := strings.Replace(string(data), "category: Imported", "category: Photos", 1)
	if t3, err := r.SaveManifest(tl.Slug, []byte(newData)); err != nil || t3.Manifest.Category != "Photos" {
		t.Fatalf("save: %v", err)
	}
	if _, err := r.SaveManifest(tl.Slug, []byte("schema: 1\nslug: renamed\ntitle: x\nentrypoint: run.sh")); err == nil {
		t.Error("slug change accepted")
	}
	if err := r.Delete(tl.Slug); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Get(tl.Slug); ok {
		t.Error("still there after delete")
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"HEIF → JPG": "heif-jpg", "  ": "script", "a__b": "a-b", "Ünïcode Tool!": "n-code-tool"} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q want %q", in, got, want)
		}
	}
}

func TestFork(t *testing.T) {
	user := t.TempDir()
	reg, err := NewRegistry("../../tools/builtin", user)
	if err != nil {
		t.Fatal(err)
	}
	ft, err := reg.Fork("instagram-saved", ForkRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if ft.Slug != "instagram-saved-custom" || ft.Builtin || !ft.Valid() || ft.Manifest.Title != "Instagram saved (custom)" {
		t.Fatalf("fork: %+v %s", ft, ft.Error)
	}
	// Helper files and the executable bit are copied; comments survive.
	for _, f := range []string{"run.sh", "gallery-dl.json", ManifestFile} {
		if _, err := os.Stat(filepath.Join(user, ft.Slug, f)); err != nil {
			t.Errorf("%s not copied: %v", f, err)
		}
	}
	if st, _ := os.Stat(filepath.Join(user, ft.Slug, "run.sh")); st == nil || st.Mode()&0o100 == 0 {
		t.Errorf("run.sh not executable: %v", st)
	}
	orig, _ := os.ReadFile("../../tools/builtin/instagram-saved/" + ManifestFile)
	forked, _ := os.ReadFile(filepath.Join(user, ft.Slug, ManifestFile))
	if strings.Count(string(orig), "#") != strings.Count(string(forked), "#") {
		t.Errorf("comments lost:\n%s", forked)
	}
	// Library rules and lane carry over, so dedup and rate limits are shared.
	if ft.Manifest.LaneName() != "instagram" || ft.Manifest.LibraryRules().Platform() != "instagram" {
		t.Errorf("lane/library: %q", ft.Manifest.LaneName())
	}

	// Forking again picks a free slug; an explicit taken slug is refused.
	if ft2, err := reg.Fork("instagram-saved", ForkRequest{}); err != nil || ft2.Slug != "instagram-saved-custom-2" {
		t.Errorf("second fork: %v %v", ft2, err)
	}
	if _, err := reg.Fork("instagram-saved", ForkRequest{Slug: "instagram-saved-custom"}); err == nil {
		t.Error("taken slug accepted")
	}
	if ft3, err := reg.Fork("youtube-video", ForkRequest{Title: "My YT"}); err != nil || ft3.Slug != "my-yt" || ft3.Manifest.Title != "My YT" {
		t.Errorf("titled fork: %v %v", ft3, err)
	}
	if _, err := reg.Fork("nope", ForkRequest{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing tool: %v", err)
	}
	// The fork is a user tool: its manifest can be saved.
	data, _ := os.ReadFile(filepath.Join(user, ft.Slug, ManifestFile))
	if _, err := reg.SaveManifest(ft.Slug, []byte(strings.Replace(string(data), "Instagram saved (custom)", "Mine", 1))); err != nil {
		t.Errorf("save forked manifest: %v", err)
	}
}
