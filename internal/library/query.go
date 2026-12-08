package library

import (
	"context"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/store/db"
)

// ItemFile is a file (or archive entry) of an item.
type ItemFile struct {
	Part    int       `json:"part"`
	Root    string    `json:"root"`
	Path    string    `json:"path"`
	Display string    `json:"display"`
	State   string    `json:"state"`
	Source  string    `json:"source"` // file | archive
	Size    int64     `json:"size,omitempty"`
	SeenAt  time.Time `json:"seen_at"`
	JobID   *int64    `json:"job_id,omitempty"`
}

// ItemView groups everything known about one item id.
type ItemView struct {
	Platform string     `json:"platform"`
	ID       string     `json:"id"`
	Files    []ItemFile `json:"files"`
}

// SearchItems finds items by id or file name (case-insensitive substring).
func (s *Service) SearchItems(ctx context.Context, q, platform string, limit int) ([]ItemView, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	like := "%" + escapeLike(strings.ToLower(strings.TrimSpace(q))) + "%"
	exact := strings.TrimSpace(q)
	cond, args := "f.state != 'unrecognised' AND (f.item_id = ? OR lower(f.path) LIKE ? ESCAPE '\\')", []any{exact, like}
	mcond, margs := "(m.item_id = ? OR lower(m.item_id) LIKE ? ESCAPE '\\')", []any{exact, like}
	if platform != "" {
		cond += " AND f.platform = ?"
		args = append(args, platform)
		mcond += " AND m.platform = ?"
		margs = append(margs, platform)
	}
	//nolint:gosec // cond/mcond are constant text; values are bound
	query := `SELECT f.platform, f.item_id, f.part, f.root, f.path, f.state, 'file', f.size, f.first_seen_at, f.job_id
	          FROM library_files f WHERE ` + cond + `
	          UNION ALL
	          SELECT m.platform, m.item_id, m.part, m.root, m.dir, 'present', 'archive', 0, m.created_at, m.job_id
	          FROM library_marks m WHERE ` + mcond + `
	          ORDER BY 1, 2, 3 LIMIT ?`
	rows, err := s.st.DB.QueryContext(ctx, query, append(append(args, margs...), limit*4)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ItemView
	idx := map[string]int{}
	for rows.Next() {
		var plat, id string
		var f ItemFile
		var seen int64
		if err := rows.Scan(&plat, &id, &f.Part, &f.Root, &f.Path, &f.State, &f.Source, &f.Size, &seen, &f.JobID); err != nil {
			return nil, err
		}
		f.SeenAt = time.UnixMilli(seen).UTC()
		f.Display = displayPath(f.Root, f.Path)
		key := plat + "\x00" + id
		i, ok := idx[key]
		if !ok {
			if len(out) >= limit {
				continue
			}
			i = len(out)
			idx[key] = i
			out = append(out, ItemView{Platform: plat, ID: id})
		}
		out[i].Files = append(out[i].Files, f)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Forget removes an item from the index: its files become "forgotten" and
// its archive entries are dropped, so the next run downloads it again.
func (s *Service) Forget(ctx context.Context, platform, id string) (int64, error) {
	n, err := s.st.ForgetItemFiles(ctx, db.ForgetItemFilesParams{Platform: platform, ItemID: id})
	if err != nil {
		return 0, err
	}
	m, err := s.st.ForgetItemMarks(ctx, db.ForgetItemMarksParams{Platform: platform, ItemID: id})
	return n + m, err
}

// UnrecognisedFile is a file no item id could be read from.
type UnrecognisedFile struct {
	Path    string `json:"path"`
	Display string `json:"display"`
	Size    int64  `json:"size"`
}

// Unrecognised lists a folder's unrecognised files.
func (s *Service) Unrecognised(ctx context.Context, folderID int64, limit, offset int) ([]UnrecognisedFile, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.st.UnrecognisedFiles(ctx, db.UnrecognisedFilesParams{FolderID: folderID, Limit: int64(limit), Offset: int64(offset)})
	if err != nil {
		return nil, err
	}
	out := make([]UnrecognisedFile, 0, len(rows))
	for _, r := range rows {
		out = append(out, UnrecognisedFile{Path: r.Path, Display: displayPath(r.Root, r.Path), Size: r.Size})
	}
	return out, nil
}

// Stats summarises the library.
type Stats struct {
	Folders      int64            `json:"folders"`
	Items        int64            `json:"items"`
	ByPlatform   map[string]int64 `json:"by_platform"`
	Files        int64            `json:"files"`
	Missing      int64            `json:"missing"`
	Unrecognised int64            `json:"unrecognised"`
	Bytes        int64            `json:"bytes"`
}

// Stats returns library totals.
func (s *Service) Stats(ctx context.Context) (Stats, error) {
	st := Stats{ByPlatform: map[string]int64{}}
	row := s.st.DB.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM library_folders),
		(SELECT COUNT(*) FROM library_files WHERE state = 'present'),
		(SELECT COUNT(*) FROM library_files WHERE state = 'missing'),
		(SELECT COUNT(*) FROM library_files WHERE state = 'unrecognised'),
		(SELECT COALESCE(SUM(size), 0) FROM library_files WHERE state IN ('present', 'unrecognised'))`)
	if err := row.Scan(&st.Folders, &st.Files, &st.Missing, &st.Unrecognised, &st.Bytes); err != nil {
		return st, err
	}
	rows, err := s.st.DB.QueryContext(ctx, `SELECT platform, COUNT(*) FROM (
		SELECT platform, item_id FROM library_files WHERE state IN ('present', 'missing')
		UNION SELECT platform, item_id FROM library_marks) GROUP BY platform`)
	if err != nil {
		return st, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var p string
		var n int64
		if err := rows.Scan(&p, &n); err != nil {
			return st, err
		}
		st.ByPlatform[p] = n
		st.Items += n
	}
	return st, rows.Err()
}
