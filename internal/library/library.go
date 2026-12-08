// Package library indexes the files in library folders, identifies the items
// they contain and answers "was this already downloaded?" for dedup.
//
// The files on disk are the source of truth: whatever appears in a library
// folder counts as downloaded, however it got there.
package library

import (
	"context"
	"errors"
	"log/slog"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// File states.
const (
	StatePresent      = "present"
	StateMissing      = "missing"
	StateForgotten    = "forgotten"
	StateUnrecognised = "unrecognised"
)

// Errors.
var (
	ErrNotFound     = errors.New("library folder not found")
	ErrNoLibrary    = errors.New("this tool has no library rules")
	ErrUnknownTool  = errors.New("unknown tool")
	ErrNotDirectory = errors.New("not a folder")
)

// Service is the library index.
type Service struct {
	st    *store.Store
	roots *fsroots.Roots
	tools *tools.Registry
	log   *slog.Logger
	now   func() time.Time

	scanMu sync.Mutex // one scan at a time
}

// New returns a library service.
func New(st *store.Store, roots *fsroots.Roots, reg *tools.Registry, logger *slog.Logger) *Service {
	return &Service{st: st, roots: roots, tools: reg, log: logger, now: time.Now}
}

// Folder is a library folder with its file counts.
type Folder struct {
	ID            int64        `json:"id"`
	Root          string       `json:"root"`
	Rel           string       `json:"rel"`
	Tool          string       `json:"tool"`
	ToolTitle     string       `json:"tool_title"`
	Platform      string       `json:"platform"`
	Recursive     bool         `json:"recursive"`
	AutoLinked    bool         `json:"auto_linked"`
	CreatedAt     time.Time    `json:"created_at"`
	LastScanAt    *time.Time   `json:"last_scan_at"`
	LastScanMs    *int64       `json:"last_scan_ms"`
	LastScanError string       `json:"last_scan_error,omitempty"`
	Counts        FolderCounts `json:"counts"`
}

// FolderCounts are a folder's file counts by state.
type FolderCounts struct {
	Present      int64 `json:"present"`
	Missing      int64 `json:"missing"`
	Forgotten    int64 `json:"forgotten"`
	Unrecognised int64 `json:"unrecognised"`
	Marks        int64 `json:"archive_entries"`
	Legacy       int64 `json:"legacy_entries"`
}

func (s *Service) toFolder(f db.LibraryFolder) Folder {
	out := Folder{
		ID: f.ID, Root: f.Root, Rel: f.Rel, Tool: f.ToolSlug, Recursive: f.Recursive != 0, AutoLinked: f.AutoLinked != 0,
		CreatedAt: time.UnixMilli(f.CreatedAt).UTC(), LastScanMs: f.LastScanMs, LastScanError: f.LastScanError,
	}
	if f.LastScanAt != nil {
		t := time.UnixMilli(*f.LastScanAt).UTC()
		out.LastScanAt = &t
	}
	if t, ok := s.tools.Get(f.ToolSlug); ok && t.Manifest != nil {
		out.ToolTitle = t.Manifest.Title
		if lib := t.Manifest.LibraryRules(); lib != nil {
			out.Platform = lib.Platform()
		}
	}
	return out
}

// Folders lists all library folders with counts.
func (s *Service) Folders(ctx context.Context) ([]Folder, error) {
	rows, err := s.st.ListLibraryFolders(ctx)
	if err != nil {
		return nil, err
	}
	counts := map[int64]*FolderCounts{}
	get := func(id int64) *FolderCounts {
		if counts[id] == nil {
			counts[id] = &FolderCounts{}
		}
		return counts[id]
	}
	fc, err := s.st.LibraryFolderCounts(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range fc {
		c := get(r.FolderID)
		switch r.State {
		case StatePresent:
			c.Present = r.N
		case StateMissing:
			c.Missing = r.N
		case StateForgotten:
			c.Forgotten = r.N
		case StateUnrecognised:
			c.Unrecognised = r.N
		}
	}
	mc, err := s.st.LibraryMarkCounts(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range mc {
		get(r.FolderID).Marks = r.N
	}
	lc, err := s.st.LegacyEntryCounts(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range lc {
		get(r.FolderID).Legacy = r.N
	}
	out := make([]Folder, 0, len(rows))
	for _, r := range rows {
		f := s.toFolder(r)
		if c := counts[r.ID]; c != nil {
			f.Counts = *c
		}
		out = append(out, f)
	}
	return out, nil
}

// Folder returns one library folder.
func (s *Service) Folder(ctx context.Context, id int64) (Folder, error) {
	all, err := s.Folders(ctx)
	if err != nil {
		return Folder{}, err
	}
	for _, f := range all {
		if f.ID == id {
			return f, nil
		}
	}
	return Folder{}, ErrNotFound
}

// rules returns the library rules of a tool (nil if it has none).
func (s *Service) rules(slug string) *tools.Library {
	t, ok := s.tools.Get(slug)
	if !ok || t.Manifest == nil {
		return nil
	}
	return t.Manifest.LibraryRules()
}

// Link makes root/rel a library folder of tool. An automatic link (a job
// wrote there) never replaces an existing folder's tool; an explicit one
// (adopt) does.
func (s *Service) Link(ctx context.Context, root, rel, tool string, recursive, auto bool) (Folder, error) {
	rel, err := fsroots.CleanRel(rel)
	if err != nil {
		return Folder{}, err
	}
	if _, err := s.roots.Resolve(root, rel); err != nil {
		return Folder{}, err
	}
	if s.rules(tool) == nil {
		if _, ok := s.tools.Get(tool); !ok {
			return Folder{}, ErrUnknownTool
		}
		return Folder{}, ErrNoLibrary
	}
	rec := int64(0)
	if recursive {
		rec = 1
	}
	existing, err := s.st.GetLibraryFolderByPath(ctx, db.GetLibraryFolderByPathParams{Root: root, Rel: rel})
	switch {
	case err == nil:
		if !auto {
			if err := s.st.UpdateLibraryFolderTool(ctx, db.UpdateLibraryFolderToolParams{
				ToolSlug: tool, Recursive: rec, AutoLinked: 0, ID: existing.ID,
			}); err != nil {
				return Folder{}, err
			}
			existing.ToolSlug, existing.Recursive, existing.AutoLinked = tool, rec, 0
		}
		return s.toFolder(existing), nil
	case !store.IsNotFound(err):
		return Folder{}, err
	}
	autoN := int64(0)
	if auto {
		autoN = 1
	}
	f, err := s.st.CreateLibraryFolder(ctx, db.CreateLibraryFolderParams{
		Root: root, Rel: rel, ToolSlug: tool, Recursive: rec, AutoLinked: autoN, CreatedAt: s.now().UnixMilli(),
	})
	if err != nil {
		return Folder{}, err
	}
	s.log.Info("library folder linked", "root", root, "rel", rel, "tool", tool, "auto", auto)
	return s.toFolder(f), nil
}

// Unlink removes a library folder from the index. Its files are re-indexed
// under an enclosing library folder, if there is one.
func (s *Service) Unlink(ctx context.Context, id int64) error {
	f, err := s.st.GetLibraryFolder(ctx, id)
	if store.IsNotFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := s.st.DeleteLibraryFolder(ctx, id); err != nil {
		return err
	}
	if _, err := s.ScanPath(ctx, f.Root, f.Rel, nil); err != nil && !errors.Is(err, fsroots.ErrInvalidPath) {
		s.log.Warn("rescan after unlink", "err", err)
	}
	return nil
}

// ancestors returns rel and every parent of it, up to the root ("").
func ancestors(rel string) []string {
	out := []string{rel}
	for rel != "" {
		rel = parentDir(rel)
		out = append(out, rel)
	}
	return out
}

func parentDir(rel string) string {
	d := path.Dir(rel)
	if d == "." || d == "/" {
		return ""
	}
	return d
}

// within reports whether p is rel or inside it ("" contains everything).
func within(p, rel string) bool {
	return rel == "" || p == rel || strings.HasPrefix(p, rel+"/")
}

// folderIndex finds the library folder a directory belongs to: the deepest
// folder that is the directory itself or a recursive ancestor of it.
type folderIndex struct {
	byRel map[string]db.LibraryFolder
	memo  map[string]*db.LibraryFolder
}

func newFolderIndex(folders []db.LibraryFolder) *folderIndex {
	fi := &folderIndex{byRel: map[string]db.LibraryFolder{}, memo: map[string]*db.LibraryFolder{}}
	for _, f := range folders {
		fi.byRel[f.Rel] = f
	}
	return fi
}

func (fi *folderIndex) forDir(dir string) *db.LibraryFolder {
	if f, ok := fi.memo[dir]; ok {
		return f
	}
	var found *db.LibraryFolder
	if f, ok := fi.byRel[dir]; ok {
		found = &f
	} else {
		for _, a := range ancestors(dir)[1:] {
			if f, ok := fi.byRel[a]; ok {
				if f.Recursive != 0 {
					found = &f
				}
				break
			}
		}
	}
	fi.memo[dir] = found
	return found
}

func (s *Service) foldersOnRoot(ctx context.Context, root string) ([]db.LibraryFolder, error) {
	all, err := s.st.ListLibraryFolders(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(f db.LibraryFolder) bool { return f.Root != root }), nil
}

// FolderForPath returns the library folder that root/rel belongs to.
func (s *Service) FolderForPath(ctx context.Context, root, rel string) (*db.LibraryFolder, error) {
	folders, err := s.foldersOnRoot(ctx, root)
	if err != nil {
		return nil, err
	}
	return newFolderIndex(folders).forDir(rel), nil
}

func displayPath(root, rel string) string {
	if rel == "" {
		return root
	}
	return root + "/" + rel
}
