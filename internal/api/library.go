package api

import (
	"errors"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/library"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

func (a *API) libraryRoutes() {
	a.Handle("GET /library/folders", a.listLibraryFolders)
	a.Handle("GET /library/folders/{id}", a.getLibraryFolder)
	a.Handle("POST /library/folders/{id}/rescan", a.rescanLibraryFolder)
	a.Handle("DELETE /library/folders/{id}", a.unlinkLibraryFolder)
	a.Handle("GET /library/folders/{id}/unrecognised", a.libraryUnrecognised)
	a.Handle("POST /library/adopt/preview", a.adoptPreview)
	a.Handle("POST /library/adopt", a.adopt)
	a.Handle("GET /library/items", a.searchLibraryItems)
	a.Handle("DELETE /library/items/{platform}/{id}", a.forgetLibraryItem)
	a.Handle("GET /library/stats", a.libraryStats)
	if a.Tools != nil {
		a.Handle("POST /tools/{slug}/preflight", a.preflight)
	}
}

func (a *API) libraryError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, library.ErrNotFound):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, library.ErrUnknownTool), errors.Is(err, library.ErrNoLibrary), errors.Is(err, library.ErrNotDirectory):
		WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, fsroots.ErrUnknownRoot), errors.Is(err, fs.ErrNotExist),
		errors.Is(err, fsroots.ErrEscape), errors.Is(err, fsroots.ErrInvalidPath), errors.Is(err, fs.ErrPermission):
		a.fsError(w, r, err)
	default:
		a.Internal(w, r, err)
	}
}

func (a *API) listLibraryFolders(w http.ResponseWriter, r *http.Request) {
	fs, err := a.Library.Folders(r.Context())
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	if fs == nil {
		fs = []library.Folder{}
	}
	WriteJSON(w, http.StatusOK, fs)
}

func (a *API) getLibraryFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := a.Library.Folder(r.Context(), id)
	if err != nil {
		a.libraryError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, f)
}

func (a *API) rescanLibraryFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	res, err := a.Library.ScanFolder(r.Context(), id)
	if err != nil {
		a.libraryError(w, r, err)
		return
	}
	f, err := a.Library.Folder(r.Context(), id)
	if err != nil {
		a.libraryError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"folder": f, "scan": res})
}

func (a *API) unlinkLibraryFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.Library.Unlink(r.Context(), id); err != nil {
		a.libraryError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) libraryUnrecognised(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	files, err := a.Library.Unrecognised(r.Context(), id, limit, max(offset, 0))
	if err != nil {
		a.libraryError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, files)
}

type adoptRequest struct {
	Root      string `json:"root"`
	Rel       string `json:"rel"`
	Tool      string `json:"tool"`
	Recursive *bool  `json:"recursive"`
}

func (a *API) adoptPreview(w http.ResponseWriter, r *http.Request) {
	var req adoptRequest
	if !ReadJSON(w, r, &req) {
		return
	}
	p, err := a.Library.PreviewAdopt(r.Context(), req.Root, req.Rel, req.Tool)
	if err != nil {
		a.libraryError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, p)
}

func (a *API) adopt(w http.ResponseWriter, r *http.Request) {
	var req adoptRequest
	if !ReadJSON(w, r, &req) {
		return
	}
	recursive := req.Recursive == nil || *req.Recursive
	res, err := a.Library.Adopt(r.Context(), req.Root, req.Rel, req.Tool, recursive)
	if err != nil {
		a.libraryError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (a *API) searchLibraryItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if strings.TrimSpace(q.Get("q")) == "" {
		WriteError(w, http.StatusBadRequest, "q is required")
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := a.Library.SearchItems(r.Context(), q.Get("q"), q.Get("platform"), limit)
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	if items == nil {
		items = []library.ItemView{}
	}
	WriteJSON(w, http.StatusOK, items)
}

func (a *API) forgetLibraryItem(w http.ResponseWriter, r *http.Request) {
	n, err := a.Library.Forget(r.Context(), r.PathValue("platform"), r.PathValue("id"))
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	if n == 0 {
		WriteError(w, http.StatusNotFound, "item not in the library")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int64{"forgotten": n})
}

func (a *API) libraryStats(w http.ResponseWriter, r *http.Request) {
	st, err := a.Library.Stats(r.Context())
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

// PreflightItem is an item id found in the run form's inputs.
type PreflightItem struct {
	URL     string          `json:"url"`
	ID      string          `json:"id"`
	Matches []library.Match `json:"matches"`
}

// PreflightResult says which of a run's inputs are already downloaded.
type PreflightResult struct {
	Supported bool            `json:"supported"` // the tool can extract item ids from its inputs
	Scope     string          `json:"scope"`     // effective dedup scope
	WillSkip  bool            `json:"will_skip"` // matches are skipped unless forced (false when dedup is off)
	Items     []PreflightItem `json:"items"`
}

// preflight extracts item ids from the URLs among a run's params and looks
// them up in the library, in the run's dedup scope (in the whole platform
// when dedup is off, for information only).
func (a *API) preflight(w http.ResponseWriter, r *http.Request) {
	t, ok := a.Tools.Get(r.PathValue("slug"))
	if !ok {
		WriteError(w, http.StatusNotFound, "tool not found")
		return
	}
	var req jobs.CreateRequest
	if !ReadJSON(w, r, &req) {
		return
	}
	res := PreflightResult{Scope: tools.ScopeOff, Items: []PreflightItem{}}
	if !t.Valid() || t.Manifest.LibraryRules() == nil || !t.Manifest.LibraryRules().HasURLID() {
		WriteJSON(w, http.StatusOK, res)
		return
	}
	m := t.Manifest
	lib := m.LibraryRules()
	res.Supported = true
	if m.Dedup != nil {
		res.Scope = m.DefaultScope()
		if req.DedupScope != "" {
			res.Scope = req.DedupScope
		}
	}
	res.WillSkip = res.Scope != tools.ScopeOff

	seen := map[string]bool{}
	var ids []string
	for _, p := range m.Params {
		if !slices.Contains([]string{tools.TypeURL, tools.TypeURLs, tools.TypeString, tools.TypeText}, p.Type) {
			continue
		}
		for _, u := range paramStrings(req.Params[p.Name]) {
			id, ok := lib.IdentifyURL(u)
			if !ok || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
			res.Items = append(res.Items, PreflightItem{URL: u, ID: id, Matches: []library.Match{}})
		}
	}
	if len(ids) == 0 {
		WriteJSON(w, http.StatusOK, res)
		return
	}
	sc := library.Scope{Kind: res.Scope, Platform: lib.Platform(), Tool: t.Slug, ExcludeMissing: req.Options.RedownloadMissing}
	switch res.Scope {
	case tools.ScopeOff:
		sc.Kind = tools.ScopePlatform
	case tools.ScopeFolder:
		if req.Out == nil || req.Out.Root == "" {
			WriteJSON(w, http.StatusOK, res) // no output folder chosen yet: nothing to compare with
			return
		}
		sc.Root, sc.Rel = req.Out.Root, outRel(t, req)
	}
	found, err := a.Library.Lookup(r.Context(), sc, ids)
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	for i := range res.Items {
		if ms := found[res.Items[i].ID]; ms != nil {
			res.Items[i].Matches = ms
		}
	}
	WriteJSON(w, http.StatusOK, res)
}

// outRel is the job's output folder (base plus the tool's subdir) as far as
// it can be worked out from possibly incomplete params.
func outRel(t *tools.Tool, req jobs.CreateRequest) string {
	base, err := fsroots.CleanRel(req.Out.Rel)
	if err != nil {
		return ""
	}
	params := req.Params
	if params == nil {
		params = map[string]any{}
	}
	values, _ := t.Manifest.ValidateParams(params)
	if values == nil {
		return base
	}
	sub, err := t.Manifest.RenderSubdir(map[string]any(values))
	if err != nil || sub == "" {
		return base
	}
	if base == "" {
		return sub
	}
	return path.Join(base, sub)
}

// paramStrings splits a param value into whitespace-separated words.
func paramStrings(v any) []string {
	switch v := v.(type) {
	case string:
		return strings.Fields(v)
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, strings.Fields(s)...)
			}
		}
		return out
	}
	return nil
}
