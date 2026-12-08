package api

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

func (a *API) toolRoutes() {
	a.Handle("GET /tools", a.listTools)
	a.Handle("GET /tools/{slug}", a.getTool)
	a.Handle("POST /tools/import", a.importTool)
	a.Handle("POST /tools/reload", a.reloadTools)
	a.Handle("POST /tools/validate", a.validateManifest)
	a.Handle("PUT /tools/{slug}/manifest", a.saveManifest)
	a.Handle("DELETE /tools/{slug}", a.deleteTool)
	a.Handle("POST /tools/{slug}/fork", a.forkTool)
	a.Handle("PUT /tools/{slug}/settings", a.putToolSettings)
}

// ToolView is a tool as returned by the API.
type ToolView struct {
	Slug         string          `json:"slug"`
	Builtin      bool            `json:"builtin"`
	Valid        bool            `json:"valid"`
	Error        string          `json:"error,omitempty"`
	Hash         string          `json:"hash"`
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	Category     string          `json:"category"`
	Icon         string          `json:"icon"`
	Lane         string          `json:"lane"`
	Platform     string          `json:"platform,omitempty"`
	HasURLID     bool            `json:"has_url_id"`
	DefaultScope string          `json:"default_scope"`
	Resumable    bool            `json:"resumable"`
	Settings     ToolSettings    `json:"settings"`
	Manifest     *tools.Manifest `json:"manifest,omitempty"`
}

func toolView(t *tools.Tool) ToolView {
	v := ToolView{Slug: t.Slug, Builtin: t.Builtin, Valid: t.Valid(), Error: t.Error, Hash: t.Hash, Title: t.Slug}
	if m := t.Manifest; m != nil {
		if m.Title != "" {
			v.Title = m.Title
		}
		v.Description, v.Category, v.Icon = m.Description, m.Category, m.Icon
		v.Lane = m.LaneName()
		v.DefaultScope = m.DefaultScope()
		v.Resumable = m.Resume != nil
		if lib := m.LibraryRules(); lib != nil {
			v.Platform = lib.Platform()
			v.HasURLID = lib.HasURLID()
		}
		if m.Secrets == nil {
			m.Secrets = []tools.SecretSpec{}
		}
		if m.Params == nil {
			m.Params = []tools.Param{}
		}
		v.Manifest = m
	}
	if v.Category == "" {
		v.Category = "Other"
	}
	return v
}

func (a *API) listTools(w http.ResponseWriter, r *http.Request) {
	list := a.Tools.List()
	settings := a.allToolSettings(r)
	out := make([]ToolView, 0, len(list))
	for _, t := range list {
		v := toolView(t)
		v.Settings = settings[t.Slug]
		out = append(out, v)
	}
	WriteJSON(w, http.StatusOK, out)
}

func (a *API) getTool(w http.ResponseWriter, r *http.Request) {
	t, ok := a.Tools.Get(r.PathValue("slug"))
	if !ok {
		WriteError(w, http.StatusNotFound, "tool not found")
		return
	}
	raw, _ := os.ReadFile(filepath.Join(t.Dir, tools.ManifestFile))
	var script string
	if t.Manifest != nil && t.Manifest.Entrypoint != "" {
		if b, err := os.ReadFile(filepath.Join(t.Dir, filepath.Base(t.Manifest.Entrypoint))); err == nil && len(b) < 512<<10 {
			script = string(b)
		}
	}
	v := toolView(t)
	v.Settings = a.toolSettings(r, t.Slug)
	WriteJSON(w, http.StatusOK, map[string]any{"tool": v, "manifest_yaml": string(raw), "script": script})
}

func (a *API) importTool(w http.ResponseWriter, r *http.Request) {
	var req tools.ImportRequest
	if !ReadJSONLimit(w, r, &req, 2<<20) {
		return
	}
	t, err := a.Tools.Import(req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, toolView(t))
}

func (a *API) reloadTools(w http.ResponseWriter, r *http.Request) {
	if err := a.Tools.Reload(); err != nil {
		a.Internal(w, r, err)
		return
	}
	a.listTools(w, r)
}

func (a *API) validateManifest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		YAML string `json:"yaml"`
	}
	if !ReadJSON(w, r, &req) {
		return
	}
	m, err := tools.Parse([]byte(req.YAML))
	problems := []string{}
	var ve *tools.ValidationError
	switch {
	case errors.As(err, &ve):
		problems = ve.Problems
	case err != nil:
		problems = []string{err.Error()}
	}
	resp := map[string]any{"valid": len(problems) == 0, "problems": problems}
	if m != nil && err == nil {
		resp["manifest"] = m
	}
	WriteJSON(w, http.StatusOK, resp)
}

func (a *API) saveManifest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		YAML string `json:"yaml"`
	}
	if !ReadJSON(w, r, &req) {
		return
	}
	t, err := a.Tools.SaveManifest(r.PathValue("slug"), []byte(req.YAML))
	var ve *tools.ValidationError
	switch {
	case errors.Is(err, fs.ErrNotExist):
		WriteError(w, http.StatusNotFound, "tool not found")
	case errors.Is(err, tools.ErrBuiltin):
		WriteError(w, http.StatusForbidden, err.Error())
	case errors.As(err, &ve):
		WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid manifest", "problems": ve.Problems})
	case err != nil:
		WriteError(w, http.StatusBadRequest, err.Error())
	default:
		WriteJSON(w, http.StatusOK, toolView(t))
	}
}

func (a *API) deleteTool(w http.ResponseWriter, r *http.Request) {
	err := a.Tools.Delete(r.PathValue("slug"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		WriteError(w, http.StatusNotFound, "tool not found")
	case errors.Is(err, tools.ErrBuiltin):
		WriteError(w, http.StatusForbidden, err.Error())
	case err != nil:
		a.Internal(w, r, err)
	default:
		_ = a.Store.DeleteToolSettings(r.Context(), r.PathValue("slug"))
		w.WriteHeader(http.StatusNoContent)
	}
}
