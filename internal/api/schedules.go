package api

import (
	"errors"
	"net/http"

	"github.com/MrNechev/CiganskaTorba/internal/scheduler"
)

func (a *API) scheduleRoutes() {
	a.Handle("GET /schedules", a.listSchedules)
	a.Handle("POST /schedules", a.createSchedule)
	a.Handle("GET /schedules/{id}", a.getSchedule)
	a.Handle("PUT /schedules/{id}", a.updateSchedule)
	a.Handle("PUT /schedules/{id}/enabled", a.enableSchedule)
	a.Handle("POST /schedules/{id}/run", a.runSchedule)
	a.Handle("DELETE /schedules/{id}", a.deleteSchedule)
}

func (a *API) scheduleError(w http.ResponseWriter, r *http.Request, err error) {
	var fe *scheduler.FieldError
	switch {
	case errors.Is(err, scheduler.ErrNotFound):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.As(err, &fe):
		WriteFieldErrors(w, "invalid schedule", fe.Fields)
	default:
		a.Internal(w, r, err)
	}
}

func (a *API) listSchedules(w http.ResponseWriter, r *http.Request) {
	list, err := a.Scheduler.List(r.Context())
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

func (a *API) getSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s, err := a.Scheduler.Get(r.Context(), id)
	if err != nil {
		a.scheduleError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, s)
}

func (a *API) createSchedule(w http.ResponseWriter, r *http.Request) {
	var in scheduler.Input
	if !ReadJSON(w, r, &in) {
		return
	}
	s, err := a.Scheduler.Create(r.Context(), in)
	if err != nil {
		a.scheduleError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, s)
}

func (a *API) updateSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in scheduler.Input
	if !ReadJSON(w, r, &in) {
		return
	}
	s, err := a.Scheduler.Update(r.Context(), id, in)
	if err != nil {
		a.scheduleError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, s)
}

func (a *API) enableSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if !ReadJSON(w, r, &req) {
		return
	}
	s, err := a.Scheduler.SetEnabled(r.Context(), id, req.Enabled)
	if err != nil {
		a.scheduleError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, s)
}

func (a *API) runSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	j, err := a.Scheduler.RunNow(r.Context(), id)
	switch {
	case scheduler.IsSkipped(err):
		WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, scheduler.ErrNotFound):
		a.scheduleError(w, r, err)
	case err != nil:
		a.jobError(w, r, err)
	default:
		WriteJSON(w, http.StatusCreated, a.Jobs.ToView(r.Context(), j))
	}
}

func (a *API) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.Scheduler.Delete(r.Context(), id); err != nil {
		a.scheduleError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
