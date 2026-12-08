package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

func (a *API) jobRoutes() {
	a.Handle("POST /jobs", a.createJob)
	a.Handle("GET /jobs", a.listJobs)
	a.Handle("GET /jobs/{id}", a.getJob)
	a.Handle("GET /jobs/{id}/log", a.jobLog)
	a.Handle("GET /jobs/{id}/files", a.jobFiles)
	a.Handle("GET /jobs/{id}/events", a.jobEvents)
	a.Handle("POST /jobs/{id}/cancel", a.cancelJob)
	a.Handle("POST /jobs/{id}/resume", a.resumeJob)
	a.Handle("POST /jobs/{id}/rerun", a.rerunJob)
	a.Handle("GET /events", a.globalEvents)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

func (a *API) jobError(w http.ResponseWriter, r *http.Request, err error) {
	var fe tools.FieldErrors
	var te *jobs.ToolError
	switch {
	case errors.As(err, &fe):
		WriteFieldErrors(w, "please fix the highlighted fields", fe)
	case errors.Is(err, jobs.ErrToolNotFound), jobs.IsNotFound(err):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.As(err, &te), errors.Is(err, jobs.ErrNotResumable):
		WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, runner.ErrNotRunning):
		WriteError(w, http.StatusConflict, err.Error())
	default:
		a.Internal(w, r, err)
	}
}

func (a *API) createJob(w http.ResponseWriter, r *http.Request) {
	var req jobs.CreateRequest
	if !ReadJSON(w, r, &req) {
		return
	}
	j, err := a.Jobs.Create(r.Context(), req)
	if err != nil {
		a.jobError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, a.Jobs.ToView(r.Context(), j))
}

func (a *API) listJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := jobs.ListFilter{Tool: q.Get("tool"), Q: q.Get("q")}
	if s := q.Get("status"); s != "" {
		f.Status = strings.Split(s, ",")
	}
	f.Page, _ = strconv.Atoi(q.Get("page"))
	f.PerPage, _ = strconv.Atoi(q.Get("per_page"))
	for key, dst := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
		if s := q.Get(key); s != "" {
			t, err := parseDate(s, key == "to")
			if err != nil {
				WriteError(w, http.StatusBadRequest, key+": "+err.Error())
				return
			}
			*dst = &t
		}
	}
	res, err := a.Jobs.List(r.Context(), f)
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// parseDate accepts RFC 3339 or YYYY-MM-DD (local time; "to" dates are inclusive).
func parseDate(s string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		return time.Time{}, errors.New("use YYYY-MM-DD or RFC 3339")
	}
	if endOfDay {
		t = t.AddDate(0, 0, 1)
	}
	return t, nil
}

func (a *API) getJob(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, err := a.Jobs.Get(r.Context(), id)
	if err != nil {
		a.jobError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, v)
}

func (a *API) jobFiles(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	files, err := a.Store.ListJobFiles(r.Context(), id)
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, files)
}

func (a *API) jobLog(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	j, err := a.Store.GetJob(r.Context(), id)
	if err != nil {
		a.jobError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="job-%d-%s.log"`, j.ID, j.ToolSlug))
	}
	if j.LogPath == "" {
		return
	}
	f, err := os.Open(j.LogPath)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		a.Internal(w, r, err)
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = io.Copy(w, f)
}

func (a *API) cancelJob(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.Runner.Cancel(r.Context(), id); err != nil {
		a.jobError(w, r, err)
		return
	}
	a.getJob(w, r)
}

func (a *API) resumeJob(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	j, err := a.Jobs.Resume(r.Context(), id)
	if err != nil {
		a.jobError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, a.Jobs.ToView(r.Context(), j))
}

func (a *API) rerunJob(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	j, err := a.Jobs.Rerun(r.Context(), id)
	if err != nil {
		a.jobError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, a.Jobs.ToView(r.Context(), j))
}

// ---- SSE ----------------------------------------------------------------------

type sseWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func newSSE(w http.ResponseWriter) *sseWriter {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	s := &sseWriter{w: w, rc: http.NewResponseController(w)}
	_ = s.rc.SetWriteDeadline(time.Time{})
	return s
}

func (s *sseWriter) send(event, id string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	var sb strings.Builder
	if id != "" {
		sb.WriteString("id: " + id + "\n")
	}
	sb.WriteString("event: " + event + "\ndata: ")
	sb.Write(b)
	sb.WriteString("\n\n")
	if _, err := io.WriteString(s.w, sb.String()); err != nil {
		return err
	}
	return s.rc.Flush()
}

func (s *sseWriter) comment(c string) error {
	if _, err := io.WriteString(s.w, ": "+c+"\n\n"); err != nil {
		return err
	}
	return s.rc.Flush()
}

// jobEvents streams a job: first the log from ?offset= (or Last-Event-ID),
// then live events until the job ends.
func (a *API) jobEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var offset int64
	if s := r.Header.Get("Last-Event-ID"); s != "" {
		offset, _ = strconv.ParseInt(s, 10, 64)
	} else if s := r.URL.Query().Get("offset"); s != "" {
		offset, _ = strconv.ParseInt(s, 10, 64)
	}
	// Subscribe before reading the job so that no event can slip through.
	sub, unsub := a.Hub.Subscribe(id)
	defer unsub()
	j, err := a.Store.GetJob(r.Context(), id)
	if err != nil {
		a.jobError(w, r, err)
		return
	}
	s := newSSE(w)
	ctx := r.Context()
	if err := s.send("status", "", runner.StatusView(j)); err != nil {
		return
	}
	sent, err := a.streamLogFile(s, j.LogPath, offset)
	if err != nil {
		return
	}
	if runner.IsFinal(j.Status) {
		_ = s.send("end", "", map[string]any{"status": j.Status})
		return
	}
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			if s.comment("ping") != nil {
				return
			}
		case ev, ok := <-sub:
			if !ok {
				return // too slow; the client reconnects with Last-Event-ID
			}
			switch ev.Type {
			case "log":
				c := ev.Data.(runner.LogChunk)
				end := c.Offset + int64(len(c.Text))
				if end <= sent {
					continue
				}
				if c.Offset < sent {
					c.Text = c.Text[sent-c.Offset:]
					c.Offset = sent
				}
				if s.send("log", strconv.FormatInt(end, 10), c) != nil {
					return
				}
				sent = end
			case "end":
				if j, err := a.Store.GetJob(context.WithoutCancel(ctx), id); err == nil {
					// The log may have grown after the last chunk we sent.
					if _, err := a.streamLogFile(s, j.LogPath, sent); err != nil {
						return
					}
					_ = s.send("status", "", runner.StatusView(j))
				}
				_ = s.send("end", "", nil)
				return
			default:
				if s.send(ev.Type, "", ev.Data) != nil {
					return
				}
			}
		}
	}
}

// streamLogFile sends the log from offset to EOF and returns the new offset.
func (a *API) streamLogFile(s *sseWriter, path string, offset int64) (int64, error) {
	if path == "" {
		return offset, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return offset, nil //nolint:nilerr // no log yet
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return offset, nil //nolint:nilerr // offset beyond EOF: nothing to send
	}
	buf := make([]byte, 64<<10)
	var carry []byte
	for {
		n, rerr := f.Read(buf)
		data := append(carry, buf[:n]...)
		carry = nil
		// Don't split a multi-byte character across events.
		cut := len(data)
		for cut > 0 && cut > len(data)-utf8.UTFMax && !utf8.Valid(data[:cut]) {
			cut--
		}
		if cut == 0 && len(data) > 0 && rerr == nil {
			carry = data
			continue
		}
		if cut < len(data) && rerr == nil {
			carry = append([]byte(nil), data[cut:]...)
			data = data[:cut]
		}
		if len(data) > 0 {
			end := offset + int64(len(data))
			if err := s.send("log", strconv.FormatInt(end, 10), runner.LogChunk{Offset: offset, Text: string(data)}); err != nil {
				return offset, err
			}
			offset = end
		}
		if rerr != nil {
			return offset, nil
		}
	}
}

// globalEvents streams status and progress of every job (dashboard).
func (a *API) globalEvents(w http.ResponseWriter, r *http.Request) {
	sub, unsub := a.Hub.SubscribeAll()
	defer unsub()
	s := newSSE(w)
	if s.comment("hello") != nil {
		return
	}
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if s.comment("ping") != nil {
				return
			}
		case ev, ok := <-sub:
			if !ok {
				return
			}
			if s.send(ev.Type, "", ev) != nil {
				return
			}
		}
	}
}
