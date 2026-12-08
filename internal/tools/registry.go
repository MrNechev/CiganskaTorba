package tools

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// ManifestFile is the manifest file name inside a tool folder.
const ManifestFile = "tool.yaml"

// Tool is a loaded tool folder. Invalid tools are kept (with Error set) so
// the UI can show what is wrong.
type Tool struct {
	Slug     string    `json:"slug"`
	Dir      string    `json:"-"`
	Builtin  bool      `json:"builtin"`
	Manifest *Manifest `json:"manifest,omitempty"`
	Error    string    `json:"error,omitempty"`
	Hash     string    `json:"hash"` // sha256 of manifest + entrypoint
}

// Valid reports whether the tool can run.
func (t *Tool) Valid() bool { return t.Error == "" && t.Manifest != nil }

// EntrypointPath is the absolute path of the script.
func (t *Tool) EntrypointPath() string { return filepath.Join(t.Dir, t.Manifest.Entrypoint) }

// Registry holds the built-in and user tools.
type Registry struct {
	builtinDir string
	userDir    string
	mu         sync.RWMutex
	tools      map[string]*Tool
}

// NewRegistry creates a registry and loads the tools.
func NewRegistry(builtinDir, userDir string) (*Registry, error) {
	r := &Registry{builtinDir: builtinDir, userDir: userDir, tools: map[string]*Tool{}}
	return r, r.Reload()
}

// UserDir is where user tools live.
func (r *Registry) UserDir() string { return r.userDir }

// Reload re-reads every tool folder.
func (r *Registry) Reload() error {
	found := map[string]*Tool{}
	var errs []error
	for _, src := range []struct {
		dir     string
		builtin bool
	}{{r.builtinDir, true}, {r.userDir, false}} {
		if src.dir == "" {
			continue
		}
		entries, err := os.ReadDir(src.dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			t := LoadDir(filepath.Join(src.dir, e.Name()), src.builtin)
			if prev, dup := found[t.Slug]; dup {
				if t.Error == "" {
					t.Error = fmt.Sprintf("slug %q is already used by %s", t.Slug, prev.Dir)
				}
				t.Slug = t.Slug + "@" + filepath.Base(filepath.Dir(t.Dir))
			}
			found[t.Slug] = t
		}
	}
	r.mu.Lock()
	r.tools = found
	r.mu.Unlock()
	return errors.Join(errs...)
}

// LoadDir loads one tool folder. Errors are recorded in Tool.Error.
func LoadDir(dir string, builtin bool) *Tool {
	t := &Tool{Slug: filepath.Base(dir), Dir: dir, Builtin: builtin}
	data, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Error = fmt.Sprintf("cannot read %s: %v", ManifestFile, err)
		return t
	}
	m, err := Parse(data)
	t.Manifest = m
	if err != nil {
		t.Error = err.Error()
		return t
	}
	if m.Slug != t.Slug {
		t.Error = fmt.Sprintf("slug %q must match the folder name %q", m.Slug, t.Slug)
		return t
	}
	ep := filepath.Join(dir, m.Entrypoint)
	st, err := os.Stat(ep)
	switch {
	case err != nil:
		t.Error = fmt.Sprintf("entrypoint %s: %v", m.Entrypoint, err)
		return t
	case st.IsDir():
		t.Error = fmt.Sprintf("entrypoint %s is a directory", m.Entrypoint)
		return t
	case st.Mode()&0o111 == 0:
		t.Error = fmt.Sprintf("entrypoint %s is not executable (chmod +x)", m.Entrypoint)
		return t
	}
	script, _ := os.ReadFile(ep)
	h := sha256.New()
	h.Write(data)
	h.Write([]byte{0})
	h.Write(script)
	t.Hash = hex.EncodeToString(h.Sum(nil))[:16]
	return t
}

// Get returns a tool by slug.
func (r *Registry) Get(slug string) (*Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[slug]
	return t, ok
}

// List returns all tools sorted by category and title.
func (r *Registry) List() []*Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*Tool, 0, len(r.tools))
	for _, t := range r.tools {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		ci, cj := category(out[i]), category(out[j])
		if ci != cj {
			return ci < cj
		}
		return strings.ToLower(title(out[i])) < strings.ToLower(title(out[j]))
	})
	return out
}

func category(t *Tool) string {
	if t.Manifest != nil && t.Manifest.Category != "" {
		return t.Manifest.Category
	}
	return "~Other"
}

func title(t *Tool) string {
	if t.Manifest != nil && t.Manifest.Title != "" {
		return t.Manifest.Title
	}
	return t.Slug
}

// ValidateDir validates every tool below dir (used by `validate-tools`).
func ValidateDir(dir string) ([]*Tool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []*Tool
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, LoadDir(filepath.Join(dir, e.Name()), true))
		}
	}
	return out, nil
}
