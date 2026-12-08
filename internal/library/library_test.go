package library

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

type env struct {
	t     *testing.T
	ctx   context.Context
	lib   *Service
	st    *store.Store
	media string // absolute path of the "media" root
}

func newEnv(t *testing.T) *env {
	t.Helper()
	tmp := t.TempDir()
	data := filepath.Join(tmp, "data")
	media := filepath.Join(data, "media")
	if err := os.MkdirAll(media, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(tmp, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	roots, err := fsroots.New(data)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := tools.NewRegistry("../../tools/builtin", filepath.Join(tmp, "usertools"))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &env{t: t, ctx: ctx, lib: New(st, roots, reg, logger), st: st, media: media}
}

// write creates files (relative to the media root) with some content.
func (e *env) write(names ...string) {
	e.t.Helper()
	for _, n := range names {
		p := filepath.Join(e.media, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			e.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"+n), 0o644); err != nil {
			e.t.Fatal(err)
		}
	}
}

func (e *env) remove(name string) {
	e.t.Helper()
	if err := os.Remove(filepath.Join(e.media, filepath.FromSlash(name))); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) link(rel, tool string) Folder {
	e.t.Helper()
	f, err := e.lib.Link(e.ctx, "media", rel, tool, true, false)
	if err != nil {
		e.t.Fatal(err)
	}
	return f
}

func (e *env) scan(rel string) ScanResult {
	e.t.Helper()
	r, err := e.lib.ScanPath(e.ctx, "media", rel, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

func (e *env) folder(id int64) Folder {
	e.t.Helper()
	f, err := e.lib.Folder(e.ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return f
}

func (e *env) known(sc Scope) []string {
	e.t.Helper()
	items, err := e.lib.KnownItems(e.ctx, sc)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, it := range items {
		out = append(out, it.ID)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.st.DB.QueryRowContext(e.ctx, q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestScanStates(t *testing.T) {
	e := newEnv(t)
	e.write(
		"ig/saved/Photo by someone [AAAAA111] (1).jpg",
		"ig/saved/Photo by someone [AAAAA111] (2).jpg",
		"ig/saved/Video by other [BBBBB222].mp4",
		"ig/saved/notes.pdf",
		"ig/saved/.hidden.jpg",
		"ig/saved/archive.txt",
		"ig/saved/x.jpg.part",
		"ig/saved/old/Photo by a [CCCCC333].jpg",
		"elsewhere/Photo by b [DDDDD444].jpg",
	)
	f := e.link("ig/saved", "instagram-saved")
	r := e.scan("")
	if r.New != 5 || r.Unrecognised != 1 {
		t.Fatalf("first scan: %+v", r)
	}
	if n := e.count(`SELECT COUNT(*) FROM library_files WHERE path LIKE 'elsewhere/%'`); n != 0 {
		t.Errorf("file outside library folders indexed: %d", n)
	}
	c := e.folder(f.ID).Counts
	if c.Present != 4 || c.Unrecognised != 1 || c.Missing != 0 {
		t.Errorf("counts %+v", c)
	}
	if f2 := e.folder(f.ID); f2.LastScanAt == nil {
		t.Error("last scan time not recorded")
	}

	// Rescan without changes: nothing new.
	if r := e.scan("ig/saved"); r.New != 0 || r.Changed != 0 || r.Missing != 0 {
		t.Errorf("idempotent rescan: %+v", r)
	}

	// Deleted files become missing (and still count for dedup), an
	// unrecognised file that goes away is dropped.
	e.remove("ig/saved/Video by other [BBBBB222].mp4")
	e.remove("ig/saved/notes.pdf")
	if r := e.scan("ig/saved"); r.Missing != 1 {
		t.Errorf("missing: %+v", r)
	}
	c = e.folder(f.ID).Counts
	if c.Present != 3 || c.Missing != 1 || c.Unrecognised != 0 {
		t.Errorf("after delete %+v", c)
	}
	sc := Scope{Kind: tools.ScopeFolder, Platform: "instagram", Root: "media", Rel: "ig/saved"}
	if got := e.known(sc); !slices.Equal(got, []string{"AAAAA111", "BBBBB222", "CCCCC333"}) {
		t.Errorf("known with missing: %v", got)
	}
	sc.ExcludeMissing = true
	if got := e.known(sc); slices.Contains(got, "BBBBB222") {
		t.Errorf("re-download missing still skips: %v", got)
	}

	// The file comes back: present again.
	e.write("ig/saved/Video by other [BBBBB222].mp4")
	e.scan("ig/saved")
	if c := e.folder(f.ID).Counts; c.Present != 4 || c.Missing != 0 {
		t.Errorf("after restore %+v", c)
	}
}

func TestNestedFolders(t *testing.T) {
	e := newEnv(t)
	e.write("ig/Photo by a [AAAAA111].jpg", "ig/profiles/someone/Photo by b [BBBBB222].jpg")
	outer := e.link("ig", "instagram-saved")
	inner := e.link("ig/profiles/someone", "instagram-profile")
	e.scan("")
	if c := e.folder(outer.ID).Counts; c.Present != 1 {
		t.Errorf("outer %+v", c)
	}
	if c := e.folder(inner.ID).Counts; c.Present != 1 {
		t.Errorf("inner %+v", c)
	}
	tool := func(slug string) []string {
		return e.known(Scope{Kind: tools.ScopeTool, Platform: "instagram", Tool: slug})
	}
	if got := tool("instagram-profile"); !slices.Equal(got, []string{"BBBBB222"}) {
		t.Errorf("tool scope: %v", got)
	}
	if got := e.known(Scope{Kind: tools.ScopePlatform, Platform: "instagram"}); len(got) != 2 {
		t.Errorf("platform scope: %v", got)
	}
	// Folder scope on the outer folder includes the nested one.
	if got := e.known(Scope{Kind: tools.ScopeFolder, Platform: "instagram", Root: "media", Rel: "ig"}); len(got) != 2 {
		t.Errorf("outer folder scope: %v", got)
	}

	// An automatic link (a job) does not take over an adopted folder.
	if f, err := e.lib.Link(e.ctx, "media", "ig/profiles/someone", "instagram-saved", true, true); err != nil || f.Tool != "instagram-profile" {
		t.Errorf("auto link changed the tool: %+v %v", f, err)
	}

	// Unlinking the inner folder moves its files to the outer one.
	if err := e.lib.Unlink(e.ctx, inner.ID); err != nil {
		t.Fatal(err)
	}
	if c := e.folder(outer.ID).Counts; c.Present != 2 {
		t.Errorf("after unlink %+v", c)
	}
	if got := tool("instagram-saved"); len(got) != 2 {
		t.Errorf("after unlink tool scope: %v", got)
	}
}

func TestPlatformScopeAcrossTools(t *testing.T) {
	e := newEnv(t)
	e.write("ig/saved/Video by x [REEL12345].mp4", "yt/Some video [abcdefghijk].mkv")
	e.link("ig/saved", "instagram-saved")
	e.link("yt", "youtube-video")
	e.link("ig/profiles/x", "instagram-profile") // empty yet: a profile run's output folder
	e.scan("")
	folder := Scope{Kind: tools.ScopeFolder, Platform: "instagram", Root: "media", Rel: "ig/profiles/x"}
	if got := e.known(folder); len(got) != 0 {
		t.Errorf("folder scope sees other folders: %v", got)
	}
	plat := Scope{Kind: tools.ScopePlatform, Platform: "instagram"}
	if got := e.known(plat); !slices.Equal(got, []string{"REEL12345"}) {
		t.Errorf("platform scope: %v", got)
	}
	m, err := e.lib.Lookup(e.ctx, plat, []string{"REEL12345", "nope"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m["REEL12345"]) != 1 || m["REEL12345"][0].Display != "media/ig/saved/Video by x [REEL12345].mp4" || len(m["nope"]) != 0 {
		t.Errorf("lookup: %+v", m)
	}
	if got := e.known(Scope{Kind: tools.ScopePlatform, Platform: "youtube"}); !slices.Equal(got, []string{"abcdefghijk"}) {
		t.Errorf("youtube: %v", got)
	}
}

func TestArchivesRoundTrip(t *testing.T) {
	e := newEnv(t)
	e.write("ig/saved/Photo by a [AAAAA111] (1).jpg", "ig/saved/Photo by a [AAAAA111] (2).jpg", "ig/saved/Video by b [BBBBB222].mp4")
	f := e.link("ig/saved", "instagram-saved")
	e.scan("")
	tool, _ := e.lib.tools.Get("instagram-saved")
	lib := tool.Manifest.LibraryRules()
	sc := Scope{Kind: tools.ScopeFolder, Platform: "instagram", Root: "media", Rel: "ig/saved"}
	dir := t.TempDir()
	a, err := e.lib.GenerateArchives(e.ctx, lib, []string{tools.ArchiveGalleryDL, tools.ArchiveYtDLP}, sc, []string{"BBBBB222"}, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readGalleryDLArchive(e.ctx, a.GalleryDL)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"instagramAAAAA111_1", "instagramAAAAA111_2"}) {
		t.Errorf("gallery-dl archive (BBBBB222 forced): %v", got)
	}
	if lines, _ := readLines(a.YtDLP); !slices.Equal(lines, []string{"instagram AAAAA111"}) {
		t.Errorf("yt-dlp archive: %v", lines)
	}

	// The downloader adds entries for items it saved (one under a name the
	// filename pattern does not recognise).
	adb, err := sql.Open("sqlite", a.GalleryDL)
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range []string{"instagramBBBBB222_1", "instagramNEWNEW99_1", "instagramNEWNEW99_2", "garbage"} {
		if _, err := adb.Exec(`INSERT INTO archive (entry) VALUES (?)`, en); err != nil {
			t.Fatal(err)
		}
	}
	_ = adb.Close()
	n, err := e.lib.IngestArchives(e.ctx, a, lib, "media", "ig/saved", 7)
	if err != nil || n != 3 {
		t.Fatalf("ingest: %d %v", n, err)
	}
	if got := e.known(sc); !slices.Equal(got, []string{"AAAAA111", "BBBBB222", "NEWNEW99"}) {
		t.Errorf("known after ingest: %v", got)
	}
	if c := e.folder(f.ID).Counts; c.Marks != 3 {
		t.Errorf("marks %+v", c)
	}
	// Marks of a folder count for a subfolder run too (folder scope).
	sub := sc
	sub.Rel = "ig/saved/deeper"
	if got := e.known(sub); !slices.Contains(got, "NEWNEW99") {
		t.Errorf("ancestor marks not in scope: %v", got)
	}
}

func TestAdoptWithLegacyArchives(t *testing.T) {
	e := newEnv(t)
	e.write(
		"old/Photo by a [AAAAA111] (1).jpg",
		"old/Photo by a [AAAAA111] (2).jpg",
		"old/Video by b [BBBBB222].mp4",
		"old/readme.txt",
	)
	// A legacy yt-dlp archive and a legacy gallery-dl archive.
	if err := os.WriteFile(filepath.Join(e.media, "old", "archive.txt"),
		[]byte("instagram CCCCC333\nyoutube abcdefghijk\nsomething else\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeGalleryDLArchive(e.ctx, filepath.Join(e.media, "old", ".archive.sqlite3"),
		[]string{"instagramDDDDD444_1", "twitter123456"}); err != nil {
		t.Fatal(err)
	}
	// Not an archive at all.
	if err := writeOtherSQLite(filepath.Join(e.media, "old", "app.sqlite3")); err != nil {
		t.Fatal(err)
	}

	p, err := e.lib.PreviewAdopt(e.ctx, "media", "/old/", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Rel != "old" || !strings.HasPrefix(p.Tool, "instagram-") || p.Total != 4 || p.Recognised != 3 || p.Unrecognised != 1 {
		t.Errorf("preview %+v", p)
	}
	if len(p.Unknown) != 1 || p.Unknown[0].Path != "old/readme.txt" {
		t.Errorf("unrecognised samples %+v", p.Unknown)
	}
	if len(p.Archives) != 2 {
		t.Fatalf("archives %+v", p.Archives)
	}
	for _, a := range p.Archives {
		want := map[string][2]int{tools.ArchiveYtDLP: {3, 2}, tools.ArchiveGalleryDL: {2, 1}}[a.Kind]
		if a.Entries != want[0] || a.Mappable != want[1] {
			t.Errorf("archive %+v", a)
		}
	}
	if _, err := e.lib.PreviewAdopt(e.ctx, "media", "old/readme.txt", ""); err != ErrNotDirectory {
		t.Errorf("file: %v", err)
	}
	if _, err := e.lib.PreviewAdopt(e.ctx, "media", "old", "nope"); err != ErrUnknownTool {
		t.Errorf("unknown tool: %v", err)
	}

	res, err := e.lib.Adopt(e.ctx, "media", "old", "instagram-saved", true)
	if err != nil {
		t.Fatal(err)
	}
	if res.MarksAdded != 3 || res.LegacyStored != 2 || res.Scan.New != 4 || res.Folder.Tool != "instagram-saved" || res.Folder.AutoLinked {
		t.Errorf("adopt %+v", res)
	}
	if c := res.Folder.Counts; c.Present != 3 || c.Unrecognised != 1 || c.Legacy != 2 || c.Marks != 3 {
		t.Errorf("counts %+v", c)
	}
	// The user's gallery-dl archive was not modified (opened read-only).
	if entries, _ := readGalleryDLArchive(e.ctx, filepath.Join(e.media, "old", ".archive.sqlite3")); len(entries) != 2 {
		t.Errorf("legacy archive changed: %v", entries)
	}

	// Everything adopted is skipped by a later run in the platform scope.
	got := e.known(Scope{Kind: tools.ScopePlatform, Platform: "instagram"})
	if !slices.Equal(got, []string{"AAAAA111", "BBBBB222", "CCCCC333", "DDDDD444"}) {
		t.Errorf("instagram items: %v", got)
	}
	if got := e.known(Scope{Kind: tools.ScopePlatform, Platform: "youtube"}); !slices.Equal(got, []string{"abcdefghijk"}) {
		t.Errorf("youtube items from the legacy archive: %v", got)
	}
}

func writeOtherSQLite(p string) error {
	d, err := sql.Open("sqlite", p)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	_, err = d.Exec(`CREATE TABLE things (x TEXT)`)
	return err
}

func TestSearchForgetStats(t *testing.T) {
	e := newEnv(t)
	e.write("ig/Photo by a [AAAAA111] (1).jpg", "ig/Photo by a [AAAAA111] (2).jpg", "ig/Video by b [BBBBB222].mp4", "ig/x.txt")
	f := e.link("ig", "instagram-saved")
	e.scan("")
	if err := e.st.AddLibraryMark(e.ctx, markParams(f.ID, "ig", "AAAAA111")); err != nil {
		t.Fatal(err)
	}

	items, err := e.lib.SearchItems(e.ctx, "aaaaa111", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "AAAAA111" || len(items[0].Files) != 3 {
		t.Fatalf("search: %+v", items)
	}
	if items, _ := e.lib.SearchItems(e.ctx, "video by", "instagram", 0); len(items) != 1 || items[0].ID != "BBBBB222" {
		t.Errorf("search by name: %+v", items)
	}
	if items, _ := e.lib.SearchItems(e.ctx, "%", "", 0); len(items) != 0 {
		t.Errorf("LIKE wildcard not escaped: %+v", items)
	}

	st, err := e.lib.Stats(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Folders != 1 || st.Items != 2 || st.ByPlatform["instagram"] != 2 || st.Files != 3 || st.Unrecognised != 1 || st.Bytes == 0 {
		t.Errorf("stats %+v", st)
	}

	// Forget: the item is no longer known, so the next run downloads it.
	n, err := e.lib.Forget(e.ctx, "instagram", "AAAAA111")
	if err != nil || n != 3 {
		t.Fatalf("forget: %d %v", n, err)
	}
	sc := Scope{Kind: tools.ScopePlatform, Platform: "instagram"}
	if got := e.known(sc); !slices.Equal(got, []string{"BBBBB222"}) {
		t.Errorf("after forget: %v", got)
	}
	// A rescan does not bring forgotten files back...
	e.scan("ig")
	if got := e.known(sc); slices.Contains(got, "AAAAA111") {
		t.Errorf("rescan un-forgot: %v", got)
	}
	// ...but a file that changes (a new download) is indexed again.
	time.Sleep(10 * time.Millisecond)
	e.write("ig/Photo by a [AAAAA111] (1).jpg")
	e.scan("ig")
	if got := e.known(sc); !slices.Contains(got, "AAAAA111") {
		t.Errorf("re-downloaded file not indexed: %v", got)
	}
}

func markParams(folderID int64, dir, id string) db.AddLibraryMarkParams {
	return db.AddLibraryMarkParams{
		Root: "media", Dir: dir, FolderID: folderID, Platform: "instagram", ItemID: id, Part: 1,
		Source: "test", CreatedAt: time.Now().UnixMilli(),
	}
}
