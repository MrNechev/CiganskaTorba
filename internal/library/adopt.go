package library

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// Sample is an example file in an adopt preview.
type Sample struct {
	Path string `json:"path"`
	ID   string `json:"id,omitempty"`
	Part int    `json:"part,omitempty"`
}

// ToolMatch is how well a tool recognises a folder's files.
type ToolMatch struct {
	Tool       string   `json:"tool"`
	Title      string   `json:"title"`
	Platform   string   `json:"platform"`
	Recognised int      `json:"recognised"`
	Samples    []Sample `json:"samples"`
}

// LegacyArchive is a downloader archive found in a folder.
type LegacyArchive struct {
	Path     string `json:"path"` // relative to the root
	Kind     string `json:"kind"` // yt-dlp | gallery-dl
	Entries  int    `json:"entries"`
	Mappable int    `json:"mappable"` // entries that map to items of the chosen tool or another tool
	entries  []string
}

// Preview is the dry run of adopting a folder.
type Preview struct {
	Root         string          `json:"root"`
	Rel          string          `json:"rel"`
	Tool         string          `json:"tool"` // chosen or best-matching tool
	Total        int             `json:"total"`
	Recognised   int             `json:"recognised"`
	Unrecognised int             `json:"unrecognised"`
	Samples      []Sample        `json:"samples"`              // recognised, for the chosen tool
	Unknown      []Sample        `json:"unrecognised_samples"` // not recognised by the chosen tool
	Tools        []ToolMatch     `json:"tools"`                // every tool with a library section, best first
	Archives     []LegacyArchive `json:"archives"`
	ExistingID   int64           `json:"existing_folder_id,omitempty"`
}

const maxSamples = 8

// libraryTools returns the valid tools that have library rules.
func (s *Service) libraryTools() []*tools.Tool {
	var out []*tools.Tool
	for _, t := range s.tools.List() {
		if t.Valid() && t.Manifest.LibraryRules() != nil {
			out = append(out, t)
		}
	}
	return out
}

// PreviewAdopt walks a folder and reports what adopting it for tool would
// index. With tool == "" the tool that recognises the most files is chosen.
func (s *Service) PreviewAdopt(ctx context.Context, root, rel, tool string) (*Preview, error) {
	rel, err := fsroots.CleanRel(rel)
	if err != nil {
		return nil, err
	}
	abs, err := s.roots.Resolve(root, rel)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(abs); err != nil {
		return nil, err
	} else if !st.IsDir() {
		return nil, ErrNotDirectory
	}
	candidates := s.libraryTools()
	if tool != "" {
		candidates = slices.DeleteFunc(candidates, func(t *tools.Tool) bool { return t.Slug != tool })
		if len(candidates) == 0 {
			if _, ok := s.tools.Get(tool); !ok {
				return nil, ErrUnknownTool
			}
			return nil, ErrNoLibrary
		}
	}
	p := &Preview{Root: root, Rel: rel, Samples: []Sample{}, Unknown: []Sample{}, Archives: []LegacyArchive{}}
	matches := make([]ToolMatch, len(candidates))
	for i, t := range candidates {
		matches[i] = ToolMatch{Tool: t.Slug, Title: t.Manifest.Title, Platform: t.Manifest.LibraryRules().Platform(), Samples: []Sample{}}
	}
	type fileInfo struct{ rel, name string }
	var files []fileInfo
	err = filepath.WalkDir(abs, func(fp string, d fs.DirEntry, err error) error {
		if err != nil {
			if fp == abs {
				return err
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := d.Name()
		if d.IsDir() {
			if fp != abs && strings.HasPrefix(name, ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		r, _ := filepath.Rel(abs, fp)
		relPath := path.Join(rel, filepath.ToSlash(r))
		if kind := archiveKind(name); kind != "" {
			p.Archives = append(p.Archives, LegacyArchive{Path: relPath, Kind: kind})
			return nil
		}
		if ignored(name) {
			return nil
		}
		files = append(files, fileInfo{relPath, name})
		for i, t := range candidates {
			if id, part, ok := t.Manifest.LibraryRules().IdentifyFilename(name); ok {
				matches[i].Recognised++
				if len(matches[i].Samples) < maxSamples {
					matches[i].Samples = append(matches[i].Samples, Sample{Path: relPath, ID: id, Part: part})
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Best match first; ties keep the registry order (by slug).
	slices.SortStableFunc(matches, func(a, b ToolMatch) int { return b.Recognised - a.Recognised })
	p.Tools = matches
	p.Total = len(files)
	if len(matches) > 0 {
		best := matches[0]
		p.Tool, p.Recognised, p.Samples = best.Tool, best.Recognised, best.Samples
		lib := s.rules(best.Tool)
		for _, f := range files {
			if len(p.Unknown) >= maxSamples {
				break
			}
			if _, _, ok := lib.IdentifyFilename(f.name); !ok {
				p.Unknown = append(p.Unknown, Sample{Path: f.rel})
			}
		}
	}
	p.Unrecognised = p.Total - p.Recognised
	// Keep only archives that can be read: a .sqlite3 file is not
	// necessarily a gallery-dl archive.
	archives := p.Archives[:0]
	for _, a := range p.Archives {
		var err error
		if a.entries, err = s.readArchive(ctx, root, a.Path, a.Kind); err != nil {
			s.log.Debug("not a downloader archive", "path", displayPath(root, a.Path), "err", err)
			continue
		}
		a.Entries = len(a.entries)
		for _, e := range a.entries {
			if _, ok := s.mapEntry(a.Kind, e, p.Tool); ok {
				a.Mappable++
			}
		}
		archives = append(archives, a)
	}
	p.Archives = archives
	if existing, _ := s.st.GetLibraryFolderByPath(ctx, db.GetLibraryFolderByPathParams{Root: root, Rel: rel}); existing.ID != 0 {
		p.ExistingID = existing.ID
	}
	return p, nil
}

// archiveKind recognises downloader archive files by name.
func archiveKind(name string) string {
	lower := strings.ToLower(name)
	switch {
	case lower == "archive.txt" || strings.HasSuffix(lower, ".archive.txt"):
		return tools.ArchiveYtDLP
	case strings.HasSuffix(lower, ".sqlite3") || strings.HasSuffix(lower, ".sqlite"):
		return tools.ArchiveGalleryDL
	}
	return ""
}

func (s *Service) readArchive(ctx context.Context, root, rel, kind string) ([]string, error) {
	abs, err := s.roots.Resolve(root, rel)
	if err != nil {
		return nil, err
	}
	if kind == tools.ArchiveGalleryDL {
		return readGalleryDLArchive(ctx, abs)
	}
	return readLines(abs)
}

// mapEntry maps an archive entry to an item, trying the preferred tool's
// format first and then every other tool's.
func (s *Service) mapEntry(kind, entry, preferred string) (Item, bool) {
	order := s.libraryTools()
	slices.SortStableFunc(order, func(a, b *tools.Tool) int {
		switch {
		case a.Slug == preferred:
			return -1
		case b.Slug == preferred:
			return 1
		}
		return 0
	})
	for _, t := range order {
		lib := t.Manifest.LibraryRules()
		if lib.ArchiveFormat(kind) == "" {
			continue
		}
		if id, part, ok := lib.ParseArchiveEntry(kind, entry); ok {
			return Item{Platform: lib.Platform(), ID: id, Part: part}, true
		}
	}
	return Item{}, false
}

// AdoptResult is the outcome of adopting a folder.
type AdoptResult struct {
	Folder       Folder     `json:"folder"`
	Scan         ScanResult `json:"scan"`
	MarksAdded   int        `json:"archive_entries_imported"`
	LegacyStored int        `json:"legacy_entries_stored"`
}

// Adopt links a folder to a tool, imports the downloader archives found in it
// and indexes it.
func (s *Service) Adopt(ctx context.Context, root, rel, tool string, recursive bool) (*AdoptResult, error) {
	p, err := s.PreviewAdopt(ctx, root, rel, tool)
	if err != nil {
		return nil, err
	}
	rel = p.Rel
	if tool == "" {
		tool = p.Tool
	}
	if tool == "" {
		return nil, ErrNoLibrary
	}
	f, err := s.Link(ctx, root, rel, tool, recursive, false)
	if err != nil {
		return nil, err
	}
	res := &AdoptResult{}
	now := s.now().UnixMilli()
	err = s.st.Tx(ctx, func(q *db.Queries, _ *sql.Tx) error {
		for _, a := range p.Archives {
			dir := parentDir(a.Path)
			for _, e := range a.entries {
				if it, ok := s.mapEntry(a.Kind, e, tool); ok {
					if err := q.AddLibraryMark(ctx, db.AddLibraryMarkParams{
						Root: root, Dir: dir, FolderID: f.ID, Platform: it.Platform, ItemID: it.ID, Part: int64(it.Part),
						Source: a.Path, CreatedAt: now,
					}); err != nil {
						return err
					}
					res.MarksAdded++
					continue
				}
				if err := q.AddLegacyEntry(ctx, db.AddLegacyEntryParams{FolderID: f.ID, Source: a.Path, Entry: e}); err != nil {
					return err
				}
				res.LegacyStored++
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if res.Scan, err = s.ScanPath(ctx, root, rel, nil); err != nil {
		return nil, err
	}
	if res.Folder, err = s.Folder(ctx, f.ID); err != nil {
		return nil, err
	}
	s.log.Info("library folder adopted", "path", displayPath(root, rel), "tool", tool,
		"files", res.Scan.Files, "archive_entries", res.MarksAdded, "legacy", res.LegacyStored)
	return res, nil
}
