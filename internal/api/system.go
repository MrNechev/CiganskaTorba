package api

import (
	"net/http"

	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/notify"
	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/toolbox"
)

func (a *API) systemRoutes() {
	if a.Toolbox != nil {
		a.Handle("GET /toolbox", a.getToolbox)
		a.Handle("POST /toolbox/update", a.updateToolbox)
		a.Handle("DELETE /toolbox/overlay", a.resetToolbox)
	}
	if a.Notifier != nil {
		a.Handle("GET /settings/webhook", a.getWebhook)
		a.Handle("PUT /settings/webhook", a.putWebhook)
		a.Handle("POST /settings/webhook/test", a.testWebhook)
	}
}

// ToolboxView is the toolbox info plus the last update job.
type ToolboxView struct {
	toolbox.Info
	UpdateTool string     `json:"update_tool"`
	LastUpdate *jobs.View `json:"last_update"`
	Updating   bool       `json:"updating"`
}

func (a *API) lastToolboxJob(r *http.Request) *jobs.View {
	res, err := a.Jobs.List(r.Context(), jobs.ListFilter{Tool: toolbox.UpdateTool, Page: 1, PerPage: 1})
	if err != nil || len(res.Jobs) == 0 {
		return nil
	}
	return &res.Jobs[0]
}

func (a *API) getToolbox(w http.ResponseWriter, r *http.Request) {
	v := ToolboxView{Info: a.Toolbox.Info(r.Context()), UpdateTool: toolbox.UpdateTool, LastUpdate: a.lastToolboxJob(r)}
	v.Updating = v.LastUpdate != nil && !runner.IsFinal(v.LastUpdate.Status)
	WriteJSON(w, http.StatusOK, v)
}

func (a *API) updateToolbox(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Pre bool `json:"pre"`
	}
	if !ReadJSON(w, r, &req) {
		return
	}
	if last := a.lastToolboxJob(r); last != nil && !runner.IsFinal(last.Status) {
		WriteError(w, http.StatusConflict, "an update is already running")
		return
	}
	j, err := a.Jobs.Create(r.Context(), jobs.CreateRequest{Tool: toolbox.UpdateTool, Params: map[string]any{"pre": req.Pre}})
	if err != nil {
		a.jobError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, a.Jobs.ToView(r.Context(), j))
}

func (a *API) resetToolbox(w http.ResponseWriter, r *http.Request) {
	if last := a.lastToolboxJob(r); last != nil && !runner.IsFinal(last.Status) {
		WriteError(w, http.StatusConflict, "an update is running; wait for it to finish")
		return
	}
	if err := a.Toolbox.Reset(); err != nil {
		a.Internal(w, r, err)
		return
	}
	a.Logger.Info("toolbox overlay removed")
	a.getToolbox(w, r)
}

func (a *API) getWebhook(w http.ResponseWriter, r *http.Request) {
	s, err := notify.Load(r.Context(), a.Store)
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, s)
}

func (a *API) putWebhook(w http.ResponseWriter, r *http.Request) {
	var s notify.Settings
	if !ReadJSON(w, r, &s) {
		return
	}
	if fields := s.Validate(); len(fields) > 0 {
		WriteFieldErrors(w, "invalid webhook settings", fields)
		return
	}
	if err := notify.Save(r.Context(), a.Store, s); err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, s)
}

// testWebhook sends a sample notification with the posted (unsaved) settings.
func (a *API) testWebhook(w http.ResponseWriter, r *http.Request) {
	var s notify.Settings
	if !ReadJSON(w, r, &s) {
		return
	}
	if fields := s.Validate(); len(fields) > 0 {
		WriteFieldErrors(w, "invalid webhook settings", fields)
		return
	}
	if s.URL == "" {
		WriteFieldErrors(w, "invalid webhook settings", map[string]string{"url": "enter a URL to test"})
		return
	}
	if err := a.Notifier.Test(r.Context(), s); err != nil {
		WriteError(w, http.StatusBadGateway, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
