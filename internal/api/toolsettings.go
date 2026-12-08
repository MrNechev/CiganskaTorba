package api

import (
	"errors"
	"io/fs"
	"net/http"
	"slices"

	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// ToolSettings are the user's per-tool defaults.
type ToolSettings struct {
	DefaultOut *jobs.FolderRef `json:"default_out"` // pre-filled output folder
	DedupScope string          `json:"dedup_scope"` // "" = the manifest's default
	Pinned     bool            `json:"pinned"`      // shown on the dashboard
}

func toolSettingsOf(s db.ToolSetting) ToolSettings {
	out := ToolSettings{DedupScope: s.DedupScope, Pinned: s.Pinned != 0}
	if s.DefaultRoot != "" {
		out.DefaultOut = &jobs.FolderRef{Root: s.DefaultRoot, Rel: s.DefaultRel}
	}
	return out
}

// allToolSettings returns the settings of every tool that has some.
func (a *API) allToolSettings(r *http.Request) map[string]ToolSettings {
	out := map[string]ToolSettings{}
	list, err := a.Store.ListToolSettings(r.Context())
	if err != nil {
		a.Logger.Warn("tool settings", "err", err)
		return out
	}
	for _, s := range list {
		out[s.ToolSlug] = toolSettingsOf(s)
	}
	return out
}

func (a *API) toolSettings(r *http.Request, slug string) ToolSettings {
	s, err := a.Store.GetToolSettings(r.Context(), slug)
	if err != nil {
		return ToolSettings{}
	}
	return toolSettingsOf(s)
}

func (a *API) putToolSettings(w http.ResponseWriter, r *http.Request) {
	t, ok := a.Tools.Get(r.PathValue("slug"))
	if !ok {
		WriteError(w, http.StatusNotFound, "tool not found")
		return
	}
	var req ToolSettings
	if !ReadJSON(w, r, &req) {
		return
	}
	fields := map[string]string{}
	row := db.UpsertToolSettingsParams{ToolSlug: t.Slug, DedupScope: req.DedupScope, UpdatedAt: store.Now()}
	if req.Pinned {
		row.Pinned = 1
	}
	if req.DedupScope != "" && !slices.Contains([]string{tools.ScopeFolder, tools.ScopeTool, tools.ScopePlatform, tools.ScopeOff}, req.DedupScope) {
		fields["dedup_scope"] = "must be folder, tool, platform or off"
	}
	if req.DefaultOut != nil && req.DefaultOut.Root != "" {
		rel, err := fsroots.CleanRel(req.DefaultOut.Rel)
		if err == nil {
			_, err = a.Roots.Resolve(req.DefaultOut.Root, rel)
		}
		if err != nil {
			fields["default_out"] = err.Error()
		}
		row.DefaultRoot, row.DefaultRel = req.DefaultOut.Root, rel
	}
	if len(fields) > 0 {
		WriteFieldErrors(w, "invalid settings", fields)
		return
	}
	if err := a.Store.UpsertToolSettings(r.Context(), row); err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, a.toolSettings(r, t.Slug))
}

func (a *API) forkTool(w http.ResponseWriter, r *http.Request) {
	var req tools.ForkRequest
	if !ReadJSON(w, r, &req) {
		return
	}
	t, err := a.Tools.Fork(r.PathValue("slug"), req)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		WriteError(w, http.StatusNotFound, "tool not found")
	case err != nil:
		WriteError(w, http.StatusBadRequest, err.Error())
	default:
		a.Logger.Info("tool forked", "from", r.PathValue("slug"), "to", t.Slug)
		v := toolView(t)
		v.Settings = a.toolSettings(r, t.Slug)
		WriteJSON(w, http.StatusCreated, v)
	}
}
