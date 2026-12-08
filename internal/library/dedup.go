package library

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// Item is one downloaded unit: (platform, id, part).
type Item struct {
	Platform string `json:"platform"`
	ID       string `json:"id"`
	Part     int    `json:"part"`
}

// Scope selects which already-downloaded items count for a run.
type Scope struct {
	Kind     string // tools.ScopeFolder | ScopeTool | ScopePlatform
	Platform string
	Tool     string // for ScopeTool
	Root     string // for ScopeFolder: the job's output folder
	Rel      string
	// ExcludeMissing makes files deleted from disk not count ("re-download missing").
	ExcludeMissing bool
}

// scopeSQL returns WHERE conditions (and args) for library_files (alias f)
// and library_marks (alias m) in a scope.
func scopeSQL(sc Scope) (files string, fargs []any, marks string, margs []any) {
	states := "f.state IN ('present','missing')"
	if sc.ExcludeMissing {
		states = "f.state = 'present'"
	}
	files, fargs = "f.platform = ? AND "+states, []any{sc.Platform}
	marks, margs = "m.platform = ?", []any{sc.Platform}
	switch sc.Kind {
	case tools.ScopeFolder:
		c, a := subtreeClause("f.path", sc.Rel)
		files += " AND f.root = ? AND " + c
		fargs = append(append(fargs, sc.Root), a...)
		// Marks recorded for this folder, anything inside it, or a folder containing it.
		mc, ma := subtreeClause("m.dir", sc.Rel)
		anc := ancestors(sc.Rel)
		marks += " AND m.root = ? AND (" + mc + " OR m.dir IN (" + placeholders(len(anc)) + "))"
		margs = append(append(margs, sc.Root), ma...)
		for _, x := range anc {
			margs = append(margs, x)
		}
	case tools.ScopeTool:
		files += " AND f.folder_id IN (SELECT id FROM library_folders WHERE tool_slug = ?)"
		fargs = append(fargs, sc.Tool)
		marks += " AND m.folder_id IN (SELECT id FROM library_folders WHERE tool_slug = ?)"
		margs = append(margs, sc.Tool)
	}
	return
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// KnownItems returns the distinct items already downloaded in a scope.
func (s *Service) KnownItems(ctx context.Context, sc Scope) ([]Item, error) {
	fw, fa, mw, ma := scopeSQL(sc)
	//nolint:gosec // conditions from scopeSQL are constant text; values are bound
	q := `SELECT f.platform, f.item_id, f.part FROM library_files f WHERE ` + fw +
		` UNION SELECT m.platform, m.item_id, m.part FROM library_marks m WHERE ` + mw
	rows, err := s.st.DB.QueryContext(ctx, q, append(fa, ma...)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Item
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.Platform, &it.ID, &it.Part); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Match is a place where an item is known to be.
type Match struct {
	ID      string    `json:"id"`
	Part    int       `json:"part"`
	Root    string    `json:"root"`
	Path    string    `json:"path"` // file path, or the folder of an archive entry
	State   string    `json:"state"`
	Source  string    `json:"source"` // file | archive
	SeenAt  time.Time `json:"seen_at"`
	JobID   *int64    `json:"job_id,omitempty"`
	Display string    `json:"display"`
}

// Lookup finds where the given ids are already downloaded in a scope.
func (s *Service) Lookup(ctx context.Context, sc Scope, ids []string) (map[string][]Match, error) {
	out := map[string][]Match{}
	if len(ids) == 0 {
		return out, nil
	}
	fw, fa, mw, ma := scopeSQL(sc)
	in := placeholders(len(ids))
	var idArgs []any
	for _, id := range ids {
		idArgs = append(idArgs, id)
	}
	//nolint:gosec // conditions from scopeSQL and placeholders are constant text; values are bound
	q := `SELECT f.item_id, f.part, f.root, f.path, f.state, 'file', f.first_seen_at, f.job_id FROM library_files f
	      WHERE ` + fw + ` AND f.item_id IN (` + in + `)
	      UNION ALL
	      SELECT m.item_id, m.part, m.root, m.dir, 'present', 'archive', m.created_at, m.job_id FROM library_marks m
	      WHERE ` + mw + ` AND m.item_id IN (` + in + `)
	      ORDER BY 1, 2, 7`
	args := append(append(append(fa, idArgs...), ma...), idArgs...)
	rows, err := s.st.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var m Match
		var seen int64
		if err := rows.Scan(&m.ID, &m.Part, &m.Root, &m.Path, &m.State, &m.Source, &seen, &m.JobID); err != nil {
			return nil, err
		}
		m.SeenAt = time.UnixMilli(seen).UTC()
		m.Display = displayPath(m.Root, m.Path)
		out[m.ID] = append(out[m.ID], m)
	}
	return out, rows.Err()
}

// Archives are the downloader archives generated for a job.
type Archives struct {
	GalleryDL string // path of the gallery-dl SQLite archive ("" if none)
	YtDLP     string // path of the yt-dlp archive.txt ("" if none)
	written   map[string]map[string]bool
	Items     int // distinct item ids skipped
}

// GenerateArchives writes the downloader archives a tool asks for into dir,
// filled with the items known in the scope (minus the forced ids).
func (s *Service) GenerateArchives(ctx context.Context, lib *tools.Library, kinds []string, sc Scope, force []string, dir string) (*Archives, error) {
	items, err := s.KnownItems(ctx, sc)
	if err != nil {
		return nil, err
	}
	items = slices.DeleteFunc(items, func(it Item) bool { return slices.Contains(force, it.ID) })
	ids := map[string]bool{}
	for _, it := range items {
		ids[it.ID] = true
	}
	a := &Archives{written: map[string]map[string]bool{}, Items: len(ids)}
	for _, kind := range kinds {
		entries := map[string]bool{}
		var list []string
		for _, it := range items {
			e := lib.ArchiveEntry(kind, it.ID, it.Part)
			if e != "" && !entries[e] {
				entries[e] = true
				list = append(list, e)
			}
		}
		slices.Sort(list)
		a.written[kind] = entries
		switch kind {
		case tools.ArchiveGalleryDL:
			a.GalleryDL = dir + "/archive.sqlite3"
			if err := writeGalleryDLArchive(ctx, a.GalleryDL, list); err != nil {
				return nil, fmt.Errorf("gallery-dl archive: %w", err)
			}
		case tools.ArchiveYtDLP:
			a.YtDLP = dir + "/archive.txt"
			if err := os.WriteFile(a.YtDLP, []byte(strings.Join(list, "\n")+"\n"), 0o600); err != nil {
				return nil, fmt.Errorf("yt-dlp archive: %w", err)
			}
		}
	}
	return a, nil
}

// writeGalleryDLArchive creates gallery-dl's archive format: a SQLite file
// with CREATE TABLE archive (entry TEXT PRIMARY KEY) WITHOUT ROWID.
func writeGalleryDLArchive(ctx context.Context, p string, entries []string) error {
	_ = os.Remove(p)
	adb, err := sql.Open("sqlite", p)
	if err != nil {
		return err
	}
	defer func() { _ = adb.Close() }()
	if _, err := adb.ExecContext(ctx, `CREATE TABLE archive (entry TEXT PRIMARY KEY) WITHOUT ROWID`); err != nil {
		return err
	}
	tx, err := adb.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	st, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO archive (entry) VALUES (?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	for _, e := range entries {
		if _, err := st.ExecContext(ctx, e); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	_ = st.Close()
	return tx.Commit()
}

// readGalleryDLArchive returns all entries of a gallery-dl archive.
func readGalleryDLArchive(ctx context.Context, p string) ([]string, error) {
	if _, err := os.Stat(p); err != nil {
		return nil, err
	}
	// Read-only, so an archive in a user's folder is never modified.
	dsn := (&url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro"}).String()
	adb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	defer func() { _ = adb.Close() }()
	rows, err := adb.QueryContext(ctx, `SELECT entry FROM archive`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// readLines returns the non-empty lines of a text file.
func readLines(p string) ([]string, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			out = append(out, l)
		}
	}
	return out, sc.Err()
}

// IngestArchives records entries the downloader added during a job as marks
// on the job's output folder, so items saved under unexpected names still
// count. It returns the number of new entries.
func (s *Service) IngestArchives(ctx context.Context, a *Archives, lib *tools.Library, root, rel string, jobID int64) (int, error) {
	folder, err := s.FolderForPath(ctx, root, rel)
	if err != nil || folder == nil {
		return 0, err
	}
	var marks []db.AddLibraryMarkParams
	now := s.now().UnixMilli()
	add := func(kind string, entries []string) {
		for _, e := range entries {
			if a.written[kind][e] {
				continue
			}
			if id, part, ok := lib.ParseArchiveEntry(kind, e); ok {
				marks = append(marks, db.AddLibraryMarkParams{
					Root: root, Dir: rel, FolderID: folder.ID, Platform: lib.Platform(), ItemID: id, Part: int64(part),
					Source: "job", JobID: &jobID, CreatedAt: now,
				})
			}
		}
	}
	if a.GalleryDL != "" {
		if entries, err := readGalleryDLArchive(ctx, a.GalleryDL); err == nil {
			add(tools.ArchiveGalleryDL, entries)
		}
	}
	if a.YtDLP != "" {
		if entries, err := readLines(a.YtDLP); err == nil {
			add(tools.ArchiveYtDLP, entries)
		}
	}
	if len(marks) == 0 {
		return 0, nil
	}
	err = s.st.Tx(ctx, func(q *db.Queries, _ *sql.Tx) error {
		for _, m := range marks {
			if err := q.AddLibraryMark(ctx, m); err != nil {
				return err
			}
		}
		return nil
	})
	return len(marks), err
}
