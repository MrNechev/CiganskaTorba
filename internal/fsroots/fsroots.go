// Package fsroots implements the "roots" (directories mounted under /data)
// and the path jail: every path the API handles is a {root, rel} pair that is
// joined, cleaned and symlink-resolved, and rejected if it escapes its root.
package fsroots

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Errors returned by the jail.
var (
	ErrUnknownRoot = errors.New("unknown root")
	ErrEscape      = errors.New("path escapes its root")
	ErrInvalidPath = errors.New("invalid path")
	ErrReadOnly    = errors.New("root is read-only")
	ErrInvalidName = errors.New("invalid folder name")
)

// Root is one directory mounted under the data dir.
type Root struct {
	Name     string `json:"name"`
	Path     string `json:"path"`     // container path, e.g. /data/array
	Writable bool   `json:"writable"` // detected, re-checked on browse
	resolved string // Path with symlinks resolved
}

// Roots holds the discovered roots.
type Roots struct {
	dataDir string
	mu      sync.RWMutex
	roots   map[string]*Root
}

// New discovers the roots below dataDir. A missing dataDir yields no roots.
func New(dataDir string) (*Roots, error) {
	r := &Roots{dataDir: dataDir, roots: map[string]*Root{}}
	return r, r.Refresh()
}

// DataDir is the directory whose children are roots.
func (r *Roots) DataDir() string { return r.dataDir }

// Refresh re-discovers the roots and their writability.
func (r *Roots) Refresh() error {
	entries, err := os.ReadDir(r.dataDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read data dir: %w", err)
	}
	found := map[string]*Root{}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		p := filepath.Join(r.dataDir, name)
		st, err := os.Stat(p) // follows symlinks
		if err != nil || !st.IsDir() {
			continue
		}
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue
		}
		found[name] = &Root{Name: name, Path: p, resolved: resolved, Writable: isWritable(resolved)}
	}
	r.mu.Lock()
	r.roots = found
	r.mu.Unlock()
	return nil
}

// List returns the roots sorted by name.
func (r *Roots) List() []Root {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Root, 0, len(r.roots))
	for _, rt := range r.roots {
		out = append(out, *rt)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Get returns a root by name, re-checking its writability.
func (r *Roots) Get(name string) (Root, error) {
	r.mu.RLock()
	rt, ok := r.roots[name]
	r.mu.RUnlock()
	if !ok {
		return Root{}, fmt.Errorf("%w: %q", ErrUnknownRoot, name)
	}
	w := isWritable(rt.resolved)
	if w != rt.Writable {
		r.mu.Lock()
		rt.Writable = w
		r.mu.Unlock()
	}
	return *rt, nil
}

// CleanRel validates and normalises a root-relative path: "" means the root
// itself; a leading slash is tolerated; ".." may not leave the root lexically.
func CleanRel(rel string) (string, error) {
	if strings.ContainsRune(rel, 0) {
		return "", ErrInvalidPath
	}
	rel = strings.ReplaceAll(rel, "\\", "/")
	rel = strings.Trim(rel, "/")
	if rel == "" || rel == "." {
		return "", nil
	}
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%w: %q", ErrEscape, rel)
	}
	return filepath.ToSlash(filepath.Clean(rel)), nil
}

// Resolve joins root and rel, resolves symlinks (for the part of the path that
// exists) and returns the absolute container path. It fails if the result is
// outside the root.
func (r *Roots) Resolve(root, rel string) (string, error) {
	rt, err := r.Get(root)
	if err != nil {
		return "", err
	}
	clean, err := CleanRel(rel)
	if err != nil {
		return "", err
	}
	joined := filepath.Join(rt.resolved, filepath.FromSlash(clean))
	resolved, err := resolveExisting(joined)
	if err != nil {
		return "", err
	}
	if !within(rt.resolved, resolved) {
		return "", fmt.Errorf("%w: %q", ErrEscape, rel)
	}
	return resolved, nil
}

// ResolveWritable is Resolve plus a check that the root is writable.
func (r *Roots) ResolveWritable(root, rel string) (string, error) {
	rt, err := r.Get(root)
	if err != nil {
		return "", err
	}
	if !rt.Writable {
		return "", fmt.Errorf("%w: %s", ErrReadOnly, root)
	}
	return r.Resolve(root, rel)
}

// Rel converts an absolute container path back into {root, rel}. It accepts
// both the mount path (/data/array/x) and the symlink-resolved path, and a
// "root/rel" form without the data-dir prefix. The result is re-validated
// through Resolve.
func (r *Roots) Rel(p string) (root, rel string, err error) {
	p = strings.TrimSpace(p)
	if p == "" || strings.ContainsRune(p, 0) {
		return "", "", ErrInvalidPath
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.dataDir, p)
	}
	p = filepath.Clean(p)
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, rt := range r.roots {
		for _, base := range []string{rt.Path, rt.resolved} {
			if within(base, p) {
				rel, _ := filepath.Rel(base, p)
				if rel == "." {
					rel = ""
				}
				return rt.Name, filepath.ToSlash(rel), nil
			}
		}
	}
	return "", "", fmt.Errorf("%w: %q is not inside any root", ErrEscape, p)
}

// Entry is one item in a directory listing.
type Entry struct {
	Name    string    `json:"name"`
	Dir     bool      `json:"dir"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mtime"`
	Hidden  bool      `json:"hidden"`
	Symlink bool      `json:"symlink,omitempty"`
}

// Listing is the result of Browse.
type Listing struct {
	Root     string  `json:"root"`
	Rel      string  `json:"rel"`
	Path     string  `json:"path"`
	Writable bool    `json:"writable"`
	Entries  []Entry `json:"entries"`
	Files    int     `json:"files"` // number of non-directory entries (also when not listed)
}

// Browse lists a directory. Directories come first; files are only included
// when withFiles is set (Files always holds their count).
func (r *Roots) Browse(root, rel string, withFiles bool) (*Listing, error) {
	rt, err := r.Get(root)
	if err != nil {
		return nil, err
	}
	clean, err := CleanRel(rel)
	if err != nil {
		return nil, err
	}
	abs, err := r.Resolve(root, clean)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	l := &Listing{Root: root, Rel: clean, Path: abs, Writable: rt.Writable && isWritable(abs), Entries: []Entry{}}
	for _, de := range des {
		info, err := de.Info()
		if err != nil {
			continue
		}
		e := Entry{Name: de.Name(), Hidden: strings.HasPrefix(de.Name(), "."), ModTime: info.ModTime()}
		if info.Mode()&fs.ModeSymlink != 0 {
			e.Symlink = true
			// Only follow symlinks that stay inside the root.
			target, err := r.Resolve(root, pathJoin(clean, de.Name()))
			if err != nil {
				continue
			}
			if st, err := os.Stat(target); err == nil {
				info = st
			}
		}
		e.Dir = info.IsDir()
		if !e.Dir {
			l.Files++
			if !withFiles {
				continue
			}
			e.Size = info.Size()
		}
		l.Entries = append(l.Entries, e)
	}
	sort.Slice(l.Entries, func(i, j int) bool {
		a, b := l.Entries[i], l.Entries[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return l, nil
}

// ValidName checks a single folder name.
func ValidName(name string) error {
	if name == "" || name == "." || name == ".." || len(name) > 255 ||
		strings.ContainsAny(name, "/\\\x00") || strings.TrimSpace(name) != name {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	return nil
}

// Mkdir creates folder name inside {root, rel} and returns the new rel path.
func (r *Roots) Mkdir(root, rel, name string) (string, error) {
	if err := ValidName(name); err != nil {
		return "", err
	}
	parent, err := r.ResolveWritable(root, rel)
	if err != nil {
		return "", err
	}
	clean, _ := CleanRel(rel)
	newRel := pathJoin(clean, name)
	target := filepath.Join(parent, name)
	if _, err := r.Resolve(root, newRel); err != nil {
		return "", err
	}
	if err := os.Mkdir(target, 0o755); err != nil {
		return "", err
	}
	return newRel, nil
}

// EnsureDir creates {root, rel} (and parents) and returns its absolute path.
func (r *Roots) EnsureDir(root, rel string) (string, error) {
	abs, err := r.ResolveWritable(root, rel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", err
	}
	// Re-check after creation: a symlink could have been created concurrently.
	again, err := r.Resolve(root, rel)
	if err != nil {
		return "", err
	}
	return again, nil
}

func pathJoin(a, b string) string {
	if a == "" {
		return b
	}
	return a + "/" + b
}

// within reports whether p is base or inside base. Both must be clean.
func within(base, p string) bool {
	return p == base || strings.HasPrefix(p, base+string(filepath.Separator))
}

// resolveExisting resolves symlinks in the longest existing prefix of p and
// appends the non-existing remainder.
func resolveExisting(p string) (string, error) {
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil {
		return resolved, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if _, lerr := os.Lstat(p); lerr == nil {
		// The entry exists but cannot be resolved: a dangling symlink whose
		// target could be anywhere. Refuse it rather than guess.
		return "", fmt.Errorf("%w: dangling symlink %q", ErrEscape, p)
	}
	parent := filepath.Dir(p)
	if parent == p {
		return p, nil
	}
	rp, err := resolveExisting(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(rp, filepath.Base(p)), nil
}

func isWritable(p string) bool {
	return syscall.Access(p, 2 /* W_OK */) == nil
}
