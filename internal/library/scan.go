package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// ScanResult summarises a scan.
type ScanResult struct {
	Files        int           `json:"files"`        // files seen on disk
	New          int           `json:"new"`          // newly indexed
	Changed      int           `json:"changed"`      // re-identified (size/mtime/folder changed)
	Missing      int           `json:"missing"`      // present → missing
	Unrecognised int           `json:"unrecognised"` // files without an item id (seen in this scan)
	Duration     time.Duration `json:"-"`
}

// MarshalJSON adds the duration in milliseconds.
func (r ScanResult) MarshalJSON() ([]byte, error) {
	type plain ScanResult
	return json.Marshal(struct {
		plain
		DurationMs int64 `json:"duration_ms"`
	}{plain(r), r.Duration.Milliseconds()})
}

// ignored reports whether a file never belongs in the index: hidden files,
// downloader temp files and archives.
func ignored(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	lower := strings.ToLower(name)
	switch lower {
	case "archive.txt", "thumbs.db", "desktop.ini":
		return true
	}
	for _, suf := range []string{".part", ".ytdl", ".tmp", ".temp", ".sqlite3", ".sqlite"} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return strings.Contains(lower, ".part-frag")
}

type fileRow struct {
	id       int64
	folderID int64
	size     int64
	mtime    int64
	state    string
	platform string
	itemID   string
	part     int64
}

// subtreeClause is a SQL condition (and args) selecting paths at or below rel.
// It uses a range instead of LIKE so it can use the (root, path) index and
// needs no escaping: '0' is the character after '/'.
func subtreeClause(col, rel string) (string, []any) {
	if rel == "" {
		return "1=1", nil
	}
	return "(" + col + " = ? OR (" + col + " > ? AND " + col + " < ?))", []any{rel, rel + "/", rel + "0"}
}

// ScanPath indexes every file at or below root/rel that belongs to a library
// folder. Files that disappeared become "missing"; new files found after a
// job are attributed to jobID (when non-nil).
func (s *Service) ScanPath(ctx context.Context, root, rel string, jobID *int64) (ScanResult, error) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	start := s.now()
	var res ScanResult

	folders, err := s.foldersOnRoot(ctx, root)
	if err != nil {
		return res, err
	}
	// Nothing to do if no library folder covers or lies inside the subtree.
	fi := newFolderIndex(folders)
	relevant := fi.forDir(rel) != nil
	for _, f := range folders {
		if within(f.Rel, rel) {
			relevant = true
		}
	}
	if !relevant {
		return res, nil
	}

	existing, err := s.loadSubtree(ctx, root, rel)
	if err != nil {
		return res, err
	}
	rulesCache := map[string]*tools.Library{}
	rulesFor := func(slug string) *tools.Library {
		l, ok := rulesCache[slug]
		if !ok {
			l = s.rules(slug)
			rulesCache[slug] = l
		}
		return l
	}

	// Walk without holding a database transaction (big trees take a while),
	// collecting the changes; then apply them in one short transaction.
	var (
		upserts []db.UpsertLibraryFileParams
		states  []db.SetLibraryFileStateParams
		deletes []int64
	)
	nowMs := s.now().UnixMilli()
	if abs, rerr := s.roots.Resolve(root, rel); rerr == nil {
		werr := filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if p == abs {
					return err
				}
				s.log.Warn("library scan", "path", p, "err", err)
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
				if p != abs && strings.HasPrefix(name, ".") {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || ignored(name) {
				return nil
			}
			relPath, err := filepath.Rel(abs, p)
			if err != nil {
				return nil //nolint:nilerr // cannot happen for paths under abs
			}
			relPath = path.Join(rel, filepath.ToSlash(relPath))
			row, had := existing[relPath]
			delete(existing, relPath)
			folder := fi.forDir(parentDir(relPath))
			if folder == nil {
				if had {
					deletes = append(deletes, row.id)
				}
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil //nolint:nilerr // vanished during the walk: it is gone
			}
			res.Files++
			size, mtime := info.Size(), info.ModTime().UnixMilli()
			if had && row.size == size && row.mtime == mtime && row.folderID == folder.ID {
				if row.state == StateUnrecognised {
					res.Unrecognised++
				}
				if row.state == StateMissing {
					states = append(states, db.SetLibraryFileStateParams{State: StatePresent, LastSeenAt: nowMs, ID: row.id})
				}
				return nil
			}
			up := db.UpsertLibraryFileParams{
				FolderID: folder.ID, Root: root, Path: relPath, Size: size, Mtime: mtime,
				FirstSeenAt: nowMs, LastSeenAt: nowMs,
			}
			lib := rulesFor(folder.ToolSlug)
			switch {
			case lib != nil:
				if id, part, ok := lib.IdentifyFilename(name); ok {
					up.State, up.Platform, up.ItemID, up.Part = StatePresent, lib.Platform(), id, int64(part)
				} else {
					up.State = StateUnrecognised
					res.Unrecognised++
				}
			case had:
				// The folder's tool is gone: keep what we knew about the file.
				up.State, up.Platform, up.ItemID, up.Part = row.state, row.platform, row.itemID, row.part
			default:
				up.State = StateUnrecognised
				res.Unrecognised++
			}
			if had {
				res.Changed++
			} else {
				res.New++
				up.JobID = jobID
			}
			upserts = append(upserts, up)
			return nil
		})
		if werr != nil && !errors.Is(werr, fs.ErrNotExist) {
			return res, werr
		}
	}
	// Whatever wasn't seen is gone from disk.
	for _, row := range existing {
		switch row.state {
		case StatePresent:
			res.Missing++
			states = append(states, db.SetLibraryFileStateParams{State: StateMissing, LastSeenAt: nowMs, ID: row.id})
		case StateUnrecognised:
			deletes = append(deletes, row.id)
		}
	}
	res.Duration = s.now().Sub(start)
	ms := res.Duration.Milliseconds()
	err = s.st.Tx(ctx, func(q *db.Queries, _ *sql.Tx) error {
		for _, up := range upserts {
			if err := q.UpsertLibraryFile(ctx, up); err != nil {
				return err
			}
		}
		for _, st := range states {
			if err := q.SetLibraryFileState(ctx, st); err != nil {
				return err
			}
		}
		for _, id := range deletes {
			if err := q.DeleteLibraryFile(ctx, id); err != nil {
				return err
			}
		}
		home := fi.forDir(rel)
		for _, f := range folders {
			// Folders covered by this scan: inside the subtree, or the one it is in.
			if within(f.Rel, rel) || (home != nil && home.ID == f.ID) {
				if err := q.FinishLibraryScan(ctx, db.FinishLibraryScanParams{LastScanAt: &nowMs, LastScanMs: &ms, LastScanError: "", ID: f.ID}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	if res.New+res.Changed+res.Missing > 0 {
		s.log.Info("library scan", "root", root, "rel", rel, "files", res.Files, "new", res.New,
			"changed", res.Changed, "missing", res.Missing, "took", res.Duration.Round(time.Millisecond))
	}
	return res, nil
}

func (s *Service) loadSubtree(ctx context.Context, root, rel string) (map[string]fileRow, error) {
	cond, args := subtreeClause("path", rel)
	//nolint:gosec // cond is constant text; values are bound
	rows, err := s.st.DB.QueryContext(ctx,
		`SELECT id, folder_id, path, size, mtime, state, platform, item_id, part FROM library_files WHERE root = ? AND `+cond,
		append([]any{root}, args...)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]fileRow{}
	for rows.Next() {
		var r fileRow
		var p string
		if err := rows.Scan(&r.id, &r.folderID, &p, &r.size, &r.mtime, &r.state, &r.platform, &r.itemID, &r.part); err != nil {
			return nil, err
		}
		out[p] = r
	}
	return out, rows.Err()
}

// ScanFolder rescans one library folder.
func (s *Service) ScanFolder(ctx context.Context, id int64) (ScanResult, error) {
	f, err := s.st.GetLibraryFolder(ctx, id)
	if err != nil {
		return ScanResult{}, ErrNotFound
	}
	res, err := s.ScanPath(ctx, f.Root, f.Rel, nil)
	if err != nil {
		now := s.now().UnixMilli()
		_ = s.st.FinishLibraryScan(ctx, db.FinishLibraryScanParams{LastScanAt: &now, LastScanError: err.Error(), ID: id})
	}
	return res, err
}

// ScanAll rescans every library folder (nested folders are covered by their
// enclosing recursive folder's scan).
func (s *Service) ScanAll(ctx context.Context) {
	folders, err := s.st.ListLibraryFolders(ctx)
	if err != nil {
		s.log.Warn("library scan", "err", err)
		return
	}
	for _, f := range folders {
		covered := false
		for _, g := range folders {
			if g.ID != f.ID && g.Root == f.Root && g.Recursive != 0 && g.Rel != f.Rel && within(f.Rel, g.Rel) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		if _, err := s.ScanFolder(ctx, f.ID); err != nil && ctx.Err() == nil {
			s.log.Warn("library scan", "folder", displayPath(f.Root, f.Rel), "err", err)
		}
	}
}

// Run scans everything at startup and then every interval, until ctx ends.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	s.ScanAll(ctx)
	if interval <= 0 {
		<-ctx.Done()
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.ScanAll(ctx)
		}
	}
}
