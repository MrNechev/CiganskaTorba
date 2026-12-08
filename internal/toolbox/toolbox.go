// Package toolbox reports the versions of the downloaders and helper programs
// in the image, and manages the overlay that "Update downloaders" installs
// newer yt-dlp / gallery-dl into.
package toolbox

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// UpdateTool is the built-in tool that upgrades the overlay.
const UpdateTool = "toolbox-update"

// overlayName is the base name the overlay directory must have; Reset refuses
// to delete anything else.
const overlayName = "toolbox-overlay"

// Packages are the pip packages the overlay can upgrade.
var Packages = []string{"yt-dlp", "gallery-dl"}

// Package is a Python package in the image and, maybe, in the overlay.
type Package struct {
	Name    string `json:"name"`
	Image   string `json:"image"`   // version installed in the image ("" if missing)
	Overlay string `json:"overlay"` // version in the overlay ("" if none)
	Active  string `json:"active"`  // the version tools use
	Stale   bool   `json:"stale"`   // the overlay's version is older than the image's
}

// Program is a helper binary.
type Program struct {
	Name    string `json:"name"`
	Version string `json:"version"` // "" if not installed
}

// Info describes the toolbox.
type Info struct {
	OverlayDir string    `json:"overlay_dir"`
	Overlay    bool      `json:"overlay"` // an overlay is installed and used
	Packages   []Package `json:"packages"`
	Programs   []Program `json:"programs"`
}

// Toolbox inspects and manages the overlay.
type Toolbox struct {
	Dir string // the overlay directory, e.g. /config/toolbox-overlay
}

// Active reports whether an overlay is installed.
func (t *Toolbox) Active() bool {
	entries, err := os.ReadDir(t.Dir)
	return err == nil && len(entries) > 0
}

// Env returns the environment changes that put the overlay first:
// PYTHONPATH and PATH. base is the environment they extend.
func (t *Toolbox) Env(base []string) []string {
	if !t.Active() {
		return nil
	}
	get := func(k string) string {
		for _, kv := range base {
			if v, ok := strings.CutPrefix(kv, k+"="); ok {
				return v
			}
		}
		return ""
	}
	pp := t.Dir
	if cur := get("PYTHONPATH"); cur != "" {
		pp += string(os.PathListSeparator) + cur
	}
	path := filepath.Join(t.Dir, "bin")
	if cur := get("PATH"); cur != "" {
		path += string(os.PathListSeparator) + cur
	}
	return []string{"PYTHONPATH=" + pp, "PATH=" + path}
}

// Reset removes the overlay, so the image's versions are used again.
func (t *Toolbox) Reset() error {
	if filepath.Base(t.Dir) != overlayName {
		return errors.New("refusing to remove an unexpected overlay path")
	}
	err := os.RemoveAll(t.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Info gathers the versions. Programs run with a short timeout each.
func (t *Toolbox) Info(ctx context.Context) Info {
	info := Info{OverlayDir: t.Dir, Overlay: t.Active()}
	var wg sync.WaitGroup
	var image map[string]string
	wg.Go(func() { image = imagePackages(ctx) })
	programs := []Program{{Name: "python"}, {Name: "ffmpeg"}, {Name: "deno"}, {Name: "exiftool"}, {Name: "imagemagick"}}
	for i := range programs {
		wg.Go(func() { programs[i].Version = programVersion(ctx, programs[i].Name) })
	}
	wg.Wait()
	overlay := t.overlayPackages()
	for _, name := range Packages {
		p := Package{Name: name, Image: image[name], Overlay: overlay[name]}
		p.Active = p.Image
		if info.Overlay && p.Overlay != "" {
			p.Active = p.Overlay
			c, ok := CompareVersions(p.Overlay, p.Image)
			p.Stale = ok && c < 0
		}
		info.Packages = append(info.Packages, p)
	}
	info.Programs = programs
	return info
}

// PruneOutdated removes the overlay when it offers nothing newer than the
// image, typically after an image upgrade: otherwise the older overlay copies
// would keep winning. It reports whether the overlay was removed. When a
// version can't be read or compared the overlay is kept.
func (t *Toolbox) PruneOutdated(ctx context.Context) (bool, error) {
	if !t.Active() {
		return false, nil
	}
	if !outdated(imagePackages(ctx), t.overlayPackages()) {
		return false, nil
	}
	return true, t.Reset()
}

// outdated reports whether every package in the overlay has the same or an
// older version than in the image.
func outdated(image, overlay map[string]string) bool {
	found := false
	for _, name := range Packages {
		ov := overlay[name]
		if ov == "" {
			continue
		}
		found = true
		c, ok := CompareVersions(ov, image[name])
		if !ok || c > 0 {
			return false
		}
	}
	return found
}

// CompareVersions compares dotted versions such as "2026.12.06",
// "2026.12.07.232651.dev0" or "1.32.22" component by component, numerically
// where both components start with digits. A version with more components
// is newer ("2026.12.07.1" > "2026.12.07"). ok is false when either version
// is empty or doesn't start with a number.
func CompareVersions(a, b string) (c int, ok bool) {
	pa, pb := versionParts(a), versionParts(b)
	if len(pa) == 0 || len(pb) == 0 {
		return 0, false
	}
	for i := range min(len(pa), len(pb)) {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1, true
			}
			return 1, true
		}
	}
	switch {
	case len(pa) < len(pb):
		return -1, true
	case len(pa) > len(pb):
		return 1, true
	}
	return 0, true
}

var leadingNum = regexp.MustCompile(`^\d+`)

// versionParts returns the leading number of each dot-separated component,
// stopping at the first component without one.
func versionParts(v string) []int {
	var out []int
	for part := range strings.SplitSeq(v, ".") {
		n := leadingNum.FindString(part)
		if n == "" {
			break
		}
		i, err := strconv.Atoi(n)
		if err != nil {
			break
		}
		out = append(out, i)
	}
	return out
}

// overlayPackages reads versions from the *.dist-info folders pip writes.
func (t *Toolbox) overlayPackages() map[string]string {
	out := map[string]string{}
	matches, _ := filepath.Glob(filepath.Join(t.Dir, "*.dist-info", "METADATA"))
	for _, m := range matches {
		name, version := readMetadata(m)
		if n := normalize(name); slices.Contains(Packages, n) {
			out[n] = version
		}
	}
	return out
}

func readMetadata(p string) (name, version string) {
	f, err := os.Open(p)
	if err != nil {
		return "", ""
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			break // end of the headers
		}
		if v, ok := strings.CutPrefix(line, "Name: "); ok {
			name = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(line, "Version: "); ok {
			version = strings.TrimSpace(v)
		}
	}
	return name, version
}

var nameSep = regexp.MustCompile(`[-_.]+`)

// normalize applies PEP 503 name normalisation ("yt_dlp" -> "yt-dlp").
func normalize(name string) string {
	return strings.ToLower(nameSep.ReplaceAllString(name, "-"))
}

// run executes a program with a timeout and without the overlay on
// PYTHONPATH, returning its combined output.
func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	env := os.Environ()
	cmd.Env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "PYTHONPATH=") })
	out, err := cmd.CombinedOutput()
	return string(out), err
}

const versionScript = `import importlib.metadata as m, json, sys
out = {}
for p in sys.argv[1:]:
    try:
        out[p] = m.version(p)
    except m.PackageNotFoundError:
        pass
print(json.dumps(out))`

func imagePackages(ctx context.Context) map[string]string {
	out := map[string]string{}
	res, err := run(ctx, "python3", append([]string{"-I", "-c", versionScript}, Packages...)...)
	if err != nil {
		return out
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(res)), &out)
	return out
}

var versionRe = regexp.MustCompile(`\d+(?:\.\d+)+(?:[-.][0-9A-Za-z]+)*`)

func programVersion(ctx context.Context, name string) string {
	var args []string
	bin := name
	switch name {
	case "python":
		bin, args = "python3", []string{"--version"}
	case "ffmpeg":
		args = []string{"-hide_banner", "-version"}
	case "deno":
		args = []string{"--version"}
	case "exiftool":
		args = []string{"-ver"}
	case "imagemagick":
		bin, args = "magick", []string{"-version"}
		if _, err := exec.LookPath(bin); err != nil {
			bin = "convert"
		}
	}
	if _, err := exec.LookPath(bin); err != nil {
		return ""
	}
	out, err := run(ctx, bin, args...)
	if err != nil && out == "" {
		return ""
	}
	first, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if v := versionRe.FindString(first); v != "" {
		return v
	}
	return strings.TrimSpace(first)
}
