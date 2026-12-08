package api

import (
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
)

// fsError maps path-jail errors to HTTP statuses.
func (a *API) fsError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, fsroots.ErrUnknownRoot), errors.Is(err, fs.ErrNotExist):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, fsroots.ErrEscape), errors.Is(err, fsroots.ErrInvalidPath),
		errors.Is(err, fsroots.ErrInvalidName):
		WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, fsroots.ErrReadOnly), errors.Is(err, fs.ErrPermission):
		WriteError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, fs.ErrExist):
		WriteError(w, http.StatusConflict, "already exists")
	default:
		a.Internal(w, r, err)
	}
}

func (a *API) listRoots(w http.ResponseWriter, r *http.Request) {
	if err := a.Roots.Refresh(); err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data_dir": a.Roots.DataDir(), "roots": a.Roots.List()})
}

func (a *API) browse(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, err := a.Roots.Browse(q.Get("root"), q.Get("rel"), q.Get("files") == "1")
	if err != nil {
		a.fsError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, l)
}

func (a *API) mkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Root string `json:"root"`
		Rel  string `json:"rel"`
		Name string `json:"name"`
	}
	if !ReadJSON(w, r, &req) {
		return
	}
	rel, err := a.Roots.Mkdir(req.Root, req.Rel, req.Name)
	if err != nil {
		a.fsError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]string{"root": req.Root, "rel": rel})
}

// resolvePath turns a pasted path (/data/array/x, array/x) into {root, rel}.
func (a *API) resolvePath(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if !ReadJSON(w, r, &req) {
		return
	}
	root, rel, err := a.Roots.Rel(req.Path)
	if err != nil {
		a.fsError(w, r, err)
		return
	}
	abs, err := a.Roots.Resolve(root, rel)
	if err != nil {
		a.fsError(w, r, err)
		return
	}
	rt, _ := a.Roots.Get(root)
	WriteJSON(w, http.StatusOK, map[string]any{"root": root, "rel": rel, "path": abs, "writable": rt.Writable})
}

func (a *API) listBookmarks(w http.ResponseWriter, r *http.Request) {
	rows, err := a.Store.ListBookmarks(r.Context())
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

func (a *API) createBookmark(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Root  string `json:"root"`
		Rel   string `json:"rel"`
		Label string `json:"label"`
	}
	if !ReadJSON(w, r, &req) {
		return
	}
	rel, err := fsroots.CleanRel(req.Rel)
	if err != nil {
		a.fsError(w, r, err)
		return
	}
	if _, err := a.Roots.Resolve(req.Root, rel); err != nil {
		a.fsError(w, r, err)
		return
	}
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = req.Root
		if rel != "" {
			label = rel[strings.LastIndex(rel, "/")+1:]
		}
	}
	row, err := a.Store.CreateBookmark(r.Context(), db.CreateBookmarkParams{
		Root: req.Root, Rel: rel, Label: label, CreatedAt: time.Now().UnixMilli(),
	})
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, row)
}

func (a *API) deleteBookmark(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	n, err := a.Store.DeleteBookmark(r.Context(), id)
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	if n == 0 {
		WriteError(w, http.StatusNotFound, "bookmark not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
