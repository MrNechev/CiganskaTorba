// Package scheduler runs tools on cron schedules.
package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// Errors.
var (
	ErrNotFound    = errors.New("schedule not found")
	ErrInvalidCron = errors.New("invalid cron expression")
)

// MinInterval is the shortest allowed "@every" interval.
const MinInterval = time.Minute

// JobCreator queues jobs (implemented by jobs.Service).
type JobCreator interface {
	Validate(ctx context.Context, req jobs.CreateRequest) error
	CreateScheduled(ctx context.Context, req jobs.CreateRequest, scheduleID int64) (db.Job, error)
}

// Service owns the schedules and the cron loop.
type Service struct {
	st    *store.Store
	jobs  JobCreator
	tools *tools.Registry
	log   *slog.Logger
	now   func() time.Time

	mu      sync.Mutex
	cron    *cron.Cron
	entries map[int64]cron.EntryID
}

// New returns a scheduler; call Run to start it.
func New(st *store.Store, jc JobCreator, reg *tools.Registry, logger *slog.Logger) *Service {
	return &Service{
		st: st, jobs: jc, tools: reg, log: logger, now: time.Now,
		cron:    cron.New(cron.WithParser(parser), cron.WithLocation(time.Local)),
		entries: map[int64]cron.EntryID{},
	}
}

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// ParseCron parses a 5-field cron expression or a descriptor such as
// "@daily" or "@every 6h".
func ParseCron(expr string) (cron.Schedule, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, fmt.Errorf("%w: empty", ErrInvalidCron)
	}
	if strings.HasPrefix(expr, "TZ=") || strings.HasPrefix(expr, "CRON_TZ=") {
		return nil, fmt.Errorf("%w: time zones are set with the TZ variable of the container", ErrInvalidCron)
	}
	sch, err := parser.Parse(expr)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidCron, err)
	}
	if every, ok := sch.(cron.ConstantDelaySchedule); ok && every.Delay < MinInterval {
		return nil, fmt.Errorf("%w: @every must be at least %s", ErrInvalidCron, MinInterval)
	}
	return sch, nil
}

// Run loads the enabled schedules and fires them until ctx ends.
func (s *Service) Run(ctx context.Context) error {
	list, err := s.st.ListSchedules(ctx)
	if err != nil {
		return err
	}
	for _, sc := range list {
		s.sync(sc)
	}
	s.cron.Start()
	s.log.Info("scheduler started", "schedules", len(list), "tz", time.Local.String())
	<-ctx.Done()
	<-s.cron.Stop().Done()
	return nil
}

// sync adds, replaces or removes the cron entry of a schedule.
func (s *Service) sync(sc db.Schedule) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.entries[sc.ID]; ok {
		s.cron.Remove(id)
		delete(s.entries, sc.ID)
	}
	if sc.Enabled == 0 {
		return
	}
	spec, err := ParseCron(sc.Cron)
	if err != nil {
		s.log.Warn("schedule has an invalid cron expression", "schedule", sc.ID, "cron", sc.Cron, "err", err)
		return
	}
	id := sc.ID
	s.entries[id] = s.cron.Schedule(spec, cron.FuncJob(func() { s.fire(id) }))
}

func (s *Service) unsync(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.entries[id]; ok {
		s.cron.Remove(e)
		delete(s.entries, id)
	}
}

// fire starts a scheduled run unless the previous one is still going.
func (s *Service) fire(id int64) {
	ctx := context.Background()
	if _, err := s.trigger(ctx, id, false); err != nil && !errors.Is(err, errSkipped) {
		s.log.Warn("scheduled run failed to start", "schedule", id, "err", err)
	}
}

var errSkipped = errors.New("not started")

// RunNow starts a schedule's run immediately (the "Run now" button).
func (s *Service) RunNow(ctx context.Context, id int64) (db.Job, error) {
	return s.trigger(ctx, id, true)
}

func (s *Service) trigger(ctx context.Context, id int64, manual bool) (db.Job, error) {
	sc, err := s.st.GetSchedule(ctx, id)
	if store.IsNotFound(err) {
		return db.Job{}, ErrNotFound
	}
	if err != nil {
		return db.Job{}, err
	}
	now := s.now().UnixMilli()
	if sc.LastRunJobID != nil {
		prev, err := s.st.GetJob(ctx, *sc.LastRunJobID)
		if err == nil && !runner.IsFinal(prev.Status) {
			why := fmt.Sprintf("the previous run (job #%d) is still %s", prev.ID, prev.Status)
			if !manual {
				msg := fmt.Sprintf("skipped at %s: %s", s.now().Format("2006-01-02 15:04"), why)
				_ = s.st.RecordScheduleRun(ctx, db.RecordScheduleRunParams{LastRunAt: sc.LastRunAt, LastRunJobID: sc.LastRunJobID, LastError: msg, ID: id})
				s.log.Info("scheduled run skipped", "schedule", id, "previous_job", prev.ID)
			}
			return db.Job{}, fmt.Errorf("%w: %s", errSkipped, why)
		}
	}
	req, err := requestOf(sc)
	if err != nil {
		return db.Job{}, err
	}
	j, err := s.jobs.CreateScheduled(ctx, req, id)
	if err != nil {
		_ = s.st.RecordScheduleRun(ctx, db.RecordScheduleRunParams{LastRunAt: &now, LastRunJobID: sc.LastRunJobID, LastError: "could not start: " + err.Error(), ID: id})
		return db.Job{}, err
	}
	if err := s.st.RecordScheduleRun(ctx, db.RecordScheduleRunParams{LastRunAt: &now, LastRunJobID: &j.ID, LastError: "", ID: id}); err != nil {
		return j, err
	}
	s.log.Info("scheduled run started", "schedule", id, "job", j.ID, "manual", manual)
	return j, nil
}

// IsSkipped reports whether RunNow refused because a run is still going.
func IsSkipped(err error) bool { return errors.Is(err, errSkipped) }

func requestOf(sc db.Schedule) (jobs.CreateRequest, error) {
	req := jobs.CreateRequest{Tool: sc.ToolSlug, DedupScope: sc.DedupScope, Params: map[string]any{}}
	if err := json.Unmarshal([]byte(sc.ParamsJson), &req.Params); err != nil {
		return req, fmt.Errorf("stored params: %w", err)
	}
	if sc.OptionsJson != "" {
		if err := json.Unmarshal([]byte(sc.OptionsJson), &req.Options); err != nil {
			return req, fmt.Errorf("stored options: %w", err)
		}
	}
	if sc.OutRoot != "" {
		req.Out = &jobs.FolderRef{Root: sc.OutRoot, Rel: sc.OutRel}
	}
	return req, nil
}

// ---- CRUD --------------------------------------------------------------------

// Schedule is the API view of a schedule.
type Schedule struct {
	ID            int64           `json:"id"`
	Name          string          `json:"name"`
	Tool          string          `json:"tool"`
	ToolTitle     string          `json:"tool_title"`
	Cron          string          `json:"cron"`
	Params        map[string]any  `json:"params"`
	Out           *jobs.FolderRef `json:"out"`
	DedupScope    string          `json:"dedup_scope"`
	Options       jobs.Options    `json:"options"`
	Enabled       bool            `json:"enabled"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
	NextRunAt     *time.Time      `json:"next_run_at"`
	LastRunAt     *time.Time      `json:"last_run_at"`
	LastRunJobID  *int64          `json:"last_run_job_id"`
	LastRunStatus string          `json:"last_run_status,omitempty"`
	LastError     string          `json:"last_error"`
}

// Input creates or changes a schedule.
type Input struct {
	Name       string          `json:"name"`
	Tool       string          `json:"tool"` // ignored on update
	Cron       string          `json:"cron"`
	Params     map[string]any  `json:"params"`
	Out        *jobs.FolderRef `json:"out"`
	DedupScope string          `json:"dedup_scope"`
	Options    jobs.Options    `json:"options"`
	Enabled    *bool           `json:"enabled"`
}

// FieldError is a validation problem with one input.
type FieldError struct {
	Fields map[string]string
}

func (e *FieldError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for k, v := range e.Fields {
		parts = append(parts, k+": "+v)
	}
	return strings.Join(parts, "; ")
}

func (s *Service) view(ctx context.Context, sc db.Schedule) Schedule {
	v := Schedule{
		ID: sc.ID, Name: sc.Name, Tool: sc.ToolSlug, ToolTitle: sc.ToolSlug, Cron: sc.Cron,
		DedupScope: sc.DedupScope, Enabled: sc.Enabled != 0, LastRunJobID: sc.LastRunJobID, LastError: sc.LastError,
		CreatedAt: time.UnixMilli(sc.CreatedAt).UTC(), UpdatedAt: time.UnixMilli(sc.UpdatedAt).UTC(),
	}
	if t, ok := s.tools.Get(sc.ToolSlug); ok && t.Manifest != nil && t.Manifest.Title != "" {
		v.ToolTitle = t.Manifest.Title
	}
	if req, err := requestOf(sc); err == nil {
		v.Params, v.Out, v.Options = req.Params, req.Out, req.Options
	}
	if v.Params == nil {
		v.Params = map[string]any{}
	}
	if sc.LastRunAt != nil {
		t := time.UnixMilli(*sc.LastRunAt).UTC()
		v.LastRunAt = &t
	}
	if sc.LastRunJobID != nil {
		if j, err := s.st.GetJob(ctx, *sc.LastRunJobID); err == nil {
			v.LastRunStatus = j.Status
		}
	}
	if v.Enabled {
		if spec, err := ParseCron(sc.Cron); err == nil {
			next := spec.Next(s.now().In(time.Local)).UTC()
			v.NextRunAt = &next
		}
	}
	return v
}

// List returns all schedules.
func (s *Service) List(ctx context.Context) ([]Schedule, error) {
	list, err := s.st.ListSchedules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Schedule, 0, len(list))
	for _, sc := range list {
		out = append(out, s.view(ctx, sc))
	}
	return out, nil
}

// Get returns one schedule.
func (s *Service) Get(ctx context.Context, id int64) (Schedule, error) {
	sc, err := s.st.GetSchedule(ctx, id)
	if store.IsNotFound(err) {
		return Schedule{}, ErrNotFound
	}
	if err != nil {
		return Schedule{}, err
	}
	return s.view(ctx, sc), nil
}

// validate checks the cron expression and the run request.
func (s *Service) validate(ctx context.Context, tool string, in Input) (jobs.CreateRequest, error) {
	req := jobs.CreateRequest{Tool: tool, Params: in.Params, Out: in.Out, DedupScope: in.DedupScope, Options: in.Options}
	if req.Params == nil {
		req.Params = map[string]any{}
	}
	fields := map[string]string{}
	if _, err := ParseCron(in.Cron); err != nil {
		fields["cron"] = err.Error()
	}
	err := s.jobs.Validate(ctx, req)
	var fe tools.FieldErrors
	switch {
	case errors.As(err, &fe):
		for k, v := range fe {
			// A missing secret is fine now: it may be added before the run.
			if !strings.HasPrefix(k, "_secret_") {
				fields[k] = v
			}
		}
	case errors.Is(err, jobs.ErrToolNotFound):
		fields["tool"] = "unknown tool"
	case err != nil:
		var te *jobs.ToolError
		if errors.As(err, &te) {
			fields["tool"] = te.Msg
		} else {
			return req, err
		}
	}
	if len(fields) > 0 {
		return req, &FieldError{Fields: fields}
	}
	return req, nil
}

func marshalRequest(req jobs.CreateRequest) (params, opts string, root, rel string) {
	p, _ := json.Marshal(req.Params)
	o, _ := json.Marshal(req.Options)
	if req.Out != nil {
		root, rel = req.Out.Root, req.Out.Rel
	}
	return string(p), string(o), root, rel
}

// defaultName is the given name, else the tool's title, else its slug.
func (s *Service) defaultName(in Input, slug string) string {
	if n := strings.TrimSpace(in.Name); n != "" {
		return n
	}
	if t, ok := s.tools.Get(slug); ok && t.Manifest != nil && t.Manifest.Title != "" {
		return t.Manifest.Title
	}
	return slug
}

// Create adds a schedule.
func (s *Service) Create(ctx context.Context, in Input) (Schedule, error) {
	req, err := s.validate(ctx, in.Tool, in)
	if err != nil {
		return Schedule{}, err
	}
	params, opts, root, rel := marshalRequest(req)
	enabled := int64(1)
	if in.Enabled != nil && !*in.Enabled {
		enabled = 0
	}
	now := s.now().UnixMilli()
	sc, err := s.st.CreateSchedule(ctx, db.CreateScheduleParams{
		Name: s.defaultName(in, in.Tool), ToolSlug: in.Tool, Cron: strings.TrimSpace(in.Cron), ParamsJson: params,
		OutRoot: root, OutRel: rel, DedupScope: in.DedupScope, OptionsJson: opts, Enabled: enabled,
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return Schedule{}, err
	}
	s.sync(sc)
	return s.view(ctx, sc), nil
}

// Update changes a schedule (its tool stays the same).
func (s *Service) Update(ctx context.Context, id int64, in Input) (Schedule, error) {
	cur, err := s.st.GetSchedule(ctx, id)
	if store.IsNotFound(err) {
		return Schedule{}, ErrNotFound
	}
	if err != nil {
		return Schedule{}, err
	}
	req, err := s.validate(ctx, cur.ToolSlug, in)
	if err != nil {
		return Schedule{}, err
	}
	params, opts, root, rel := marshalRequest(req)
	enabled := cur.Enabled
	if in.Enabled != nil {
		enabled = 0
		if *in.Enabled {
			enabled = 1
		}
	}
	sc, err := s.st.UpdateSchedule(ctx, db.UpdateScheduleParams{
		Name: s.defaultName(in, cur.ToolSlug), Cron: strings.TrimSpace(in.Cron), ParamsJson: params,
		OutRoot: root, OutRel: rel, DedupScope: in.DedupScope, OptionsJson: opts, Enabled: enabled,
		UpdatedAt: s.now().UnixMilli(), ID: id,
	})
	if err != nil {
		return Schedule{}, err
	}
	s.sync(sc)
	return s.view(ctx, sc), nil
}

// SetEnabled pauses or resumes a schedule.
func (s *Service) SetEnabled(ctx context.Context, id int64, enabled bool) (Schedule, error) {
	e := int64(0)
	if enabled {
		e = 1
	}
	n, err := s.st.SetScheduleEnabled(ctx, db.SetScheduleEnabledParams{Enabled: e, UpdatedAt: s.now().UnixMilli(), ID: id})
	if err != nil {
		return Schedule{}, err
	}
	if n == 0 {
		return Schedule{}, ErrNotFound
	}
	sc, err := s.st.GetSchedule(ctx, id)
	if err != nil {
		return Schedule{}, err
	}
	s.sync(sc)
	return s.view(ctx, sc), nil
}

// Delete removes a schedule. Its past jobs stay in the history.
func (s *Service) Delete(ctx context.Context, id int64) error {
	n, err := s.st.DeleteSchedule(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	s.unsync(id)
	return nil
}

// Active reports how many schedules are registered with the cron loop.
func (s *Service) Active() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}
