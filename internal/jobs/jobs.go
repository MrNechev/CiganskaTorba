// Package jobs implements the job lifecycle on top of the runner: creating
// jobs from run requests, resume and re-run, history search and the views
// returned by the API.
package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// Errors.
var (
	ErrToolNotFound = errors.New("tool not found")
	ErrNotResumable = errors.New("this job cannot be resumed")
)

// ToolError is returned for invalid tools.
type ToolError struct{ Msg string }

func (e *ToolError) Error() string { return e.Msg }

// SecretChecker reports which secrets exist (implemented by the secrets service).
type SecretChecker interface {
	Exists(ctx context.Context, name string) (bool, error)
}

// Service manages jobs.
type Service struct {
	Store   *store.Store
	Tools   *tools.Registry
	Roots   *fsroots.Roots
	Runner  *runner.Runner
	Hub     *runner.Hub
	Secrets SecretChecker // optional
}

// FolderRef is a {root, rel} pair.
type FolderRef struct {
	Root string `json:"root"`
	Rel  string `json:"rel"`
}

// Options are per-run options stored with the job.
type Options struct {
	RedownloadMissing bool     `json:"redownload_missing,omitempty"`
	Force             []string `json:"force,omitempty"` // item ids to download even if known ("download anyway")
}

// CreateRequest is the body of POST /jobs.
type CreateRequest struct {
	Tool       string         `json:"tool"`
	Params     map[string]any `json:"params"`
	Out        *FolderRef     `json:"out"`
	DedupScope string         `json:"dedup_scope"`
	Options    Options        `json:"options"`
}

// Create validates a run request and queues a job.
func (s *Service) Create(ctx context.Context, req CreateRequest) (db.Job, error) {
	return s.create(ctx, req, "manual", nil)
}

// CreateScheduled queues a job for a schedule.
func (s *Service) CreateScheduled(ctx context.Context, req CreateRequest, scheduleID int64) (db.Job, error) {
	j, err := s.create(ctx, req, "schedule", nil)
	if err != nil {
		return j, err
	}
	j.ScheduleID = &scheduleID
	return j, s.Store.SetJobSchedule(ctx, db.SetJobScheduleParams{ScheduleID: &scheduleID, ID: j.ID})
}

// Validate checks a run request without queueing it (used for schedules).
func (s *Service) Validate(ctx context.Context, req CreateRequest) error {
	_, err := s.prepare(ctx, req)
	return err
}

// preparedJob is a validated run request.
type preparedJob struct {
	tool                              *tools.Tool
	values                            tools.Values
	outRoot, outBase, outRel, outPath string
	scope                             string
}

func (s *Service) create(ctx context.Context, req CreateRequest, trigger string, parent *int64) (db.Job, error) {
	p, err := s.prepare(ctx, req)
	if err != nil {
		return db.Job{}, err
	}
	t := p.tool
	paramsJSON, err := json.Marshal(storedValues(p.values))
	if err != nil {
		return db.Job{}, err
	}
	optsJSON, _ := json.Marshal(req.Options)
	j, err := s.Store.CreateJob(ctx, db.CreateJobParams{
		ToolSlug: t.Slug, ToolVersionHash: t.Hash, ParamsJson: string(paramsJSON),
		OutRoot: p.outRoot, OutBaseRel: p.outBase, OutRel: p.outRel, OutPath: p.outPath,
		CreatedAt: store.Now(), ParentJobID: parent, Trigger: trigger,
		DedupScope: p.scope, OptionsJson: string(optsJSON),
	})
	if err != nil {
		return db.Job{}, err
	}
	s.Hub.Publish(runner.Event{Type: "status", JobID: j.ID, Data: runner.StatusView(j)})
	s.Runner.Wake()
	return j, nil
}

func (s *Service) prepare(ctx context.Context, req CreateRequest) (*preparedJob, error) {
	t, ok := s.Tools.Get(req.Tool)
	if !ok {
		return nil, ErrToolNotFound
	}
	if !t.Valid() {
		return nil, &ToolError{Msg: "tool is invalid: " + t.Error}
	}
	m := t.Manifest
	if req.Params == nil {
		req.Params = map[string]any{}
	}
	values, err := m.ValidateParams(req.Params)
	fe := tools.FieldErrors{}
	var ve tools.FieldErrors
	if errors.As(err, &ve) {
		fe = ve
	} else if err != nil {
		return nil, err
	}

	for name, v := range values {
		f, ok := v.(tools.FolderValue)
		if !ok {
			continue
		}
		rel, err := fsroots.CleanRel(f.Rel)
		if err != nil {
			fe[name] = err.Error()
			continue
		}
		p, err := s.Roots.Resolve(f.Root, rel)
		if err != nil {
			fe[name] = err.Error()
			continue
		}
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			fe[name] = "folder does not exist"
			continue
		}
		values[name] = tools.FolderValue{Root: f.Root, Rel: rel, Path: p}
	}

	var outRoot, outBase, outRel, outPath string
	switch {
	case m.Output == nil:
	case req.Out == nil || req.Out.Root == "":
		if m.Output.Required {
			fe["_output"] = "choose an output folder"
		}
	default:
		base, err := fsroots.CleanRel(req.Out.Rel)
		if err == nil {
			_, err = s.Roots.ResolveWritable(req.Out.Root, base)
		}
		if err != nil {
			fe["_output"] = err.Error()
			break
		}
		sub, err := m.RenderSubdir(map[string]any(values))
		if err != nil {
			fe["_output"] = err.Error()
			break
		}
		rel := base
		if sub != "" {
			rel = path.Join(base, sub)
			if base == "" {
				rel = sub
			}
		}
		p, err := s.Roots.ResolveWritable(req.Out.Root, rel)
		if err != nil {
			fe["_output"] = err.Error()
			break
		}
		outRoot, outBase, outRel, outPath = req.Out.Root, base, rel, p
	}

	scope := tools.ScopeOff
	if m.Library != nil && m.Dedup != nil {
		scope = m.DefaultScope()
		if req.DedupScope != "" {
			if !slices.Contains([]string{tools.ScopeFolder, tools.ScopeTool, tools.ScopePlatform, tools.ScopeOff}, req.DedupScope) {
				fe["_dedup_scope"] = "must be folder, tool, platform or off"
			}
			scope = req.DedupScope
		}
	}

	if s.Secrets != nil {
		for _, sec := range m.Secrets {
			if !sec.Required {
				continue
			}
			ok, err := s.Secrets.Exists(ctx, sec.Name)
			if err != nil {
				return nil, err
			}
			if !ok {
				fe["_secret_"+sec.Name] = fmt.Sprintf("secret %q is required; add it on the Secrets page", sec.Name)
			}
		}
	}
	if len(fe) > 0 {
		return nil, fe
	}
	return &preparedJob{
		tool: t, values: values, outRoot: outRoot, outBase: outBase, outRel: outRel, outPath: outPath, scope: scope,
	}, nil
}

// storedValues drops resolved paths from folder values: they are re-resolved
// at run time.
func storedValues(v tools.Values) map[string]any {
	out := map[string]any{}
	for k, x := range v {
		if f, ok := x.(tools.FolderValue); ok {
			out[k] = map[string]string{"root": f.Root, "rel": f.Rel}
			continue
		}
		out[k] = x
	}
	return out
}

// requestFrom rebuilds a run request from a job.
func requestFrom(j db.Job) CreateRequest {
	var params map[string]any
	_ = json.Unmarshal([]byte(j.ParamsJson), &params)
	var opts Options
	_ = json.Unmarshal([]byte(j.OptionsJson), &opts)
	req := CreateRequest{Tool: j.ToolSlug, Params: params, DedupScope: j.DedupScope, Options: opts}
	if j.OutRoot != "" {
		req.Out = &FolderRef{Root: j.OutRoot, Rel: j.OutBaseRel}
	}
	return req
}

// Rerun queues a copy of a job.
func (s *Service) Rerun(ctx context.Context, id int64) (db.Job, error) {
	j, err := s.Store.GetJob(ctx, id)
	if err != nil {
		return db.Job{}, err
	}
	return s.create(ctx, requestFrom(j), "rerun", &j.ID)
}

// Resume queues a continuation of a stopped job with its resume token.
func (s *Service) Resume(ctx context.Context, id int64) (db.Job, error) {
	j, err := s.Store.GetJob(ctx, id)
	if err != nil {
		return db.Job{}, err
	}
	t, ok := s.Tools.Get(j.ToolSlug)
	if !ok || !t.Valid() {
		return db.Job{}, ErrToolNotFound
	}
	if j.ResumeToken == "" || t.Manifest.Resume == nil || t.Manifest.Param(t.Manifest.Resume.Param) == nil || !runner.IsFinal(j.Status) {
		return db.Job{}, ErrNotResumable
	}
	req := requestFrom(j)
	req.Params[t.Manifest.Resume.Param] = j.ResumeToken
	return s.create(ctx, req, "resume", &j.ID)
}

// View is a job as returned by the API.
type View struct {
	ID          int64           `json:"id"`
	Tool        string          `json:"tool"`
	ToolTitle   string          `json:"tool_title"`
	ToolVersion string          `json:"tool_version"`
	Status      string          `json:"status"`
	ExitCode    *int64          `json:"exit_code"`
	Error       string          `json:"error"`
	CreatedAt   time.Time       `json:"created_at"`
	StartedAt   *time.Time      `json:"started_at"`
	FinishedAt  *time.Time      `json:"finished_at"`
	DurationMS  *int64          `json:"duration_ms"`
	Params      map[string]any  `json:"params"`
	Out         *OutView        `json:"out"`
	Trigger     string          `json:"trigger"`
	ParentJobID *int64          `json:"parent_job_id"`
	ScheduleID  *int64          `json:"schedule_id"`
	DedupScope  string          `json:"dedup_scope"`
	Options     Options         `json:"options"`
	Progress    runner.Progress `json:"progress"`
	ResumeToken string          `json:"resume_token"`
	Resumable   bool            `json:"resumable"`
	Files       int64           `json:"files"`
	LogSize     int64           `json:"log_size"`
}

// OutView describes the output folder of a job.
type OutView struct {
	Root    string `json:"root"`
	BaseRel string `json:"base_rel"`
	Rel     string `json:"rel"`
	Path    string `json:"path"`
}

func msPtr(ms *int64) *time.Time {
	if ms == nil {
		return nil
	}
	t := time.UnixMilli(*ms)
	return &t
}

// ToView converts a job row.
func (s *Service) ToView(ctx context.Context, j db.Job) View {
	v := View{
		ID: j.ID, Tool: j.ToolSlug, ToolTitle: j.ToolSlug, ToolVersion: j.ToolVersionHash, Status: j.Status,
		ExitCode: j.ExitCode, Error: j.Error, CreatedAt: time.UnixMilli(j.CreatedAt),
		StartedAt: msPtr(j.StartedAt), FinishedAt: msPtr(j.FinishedAt), Trigger: j.Trigger,
		ParentJobID: j.ParentJobID, ScheduleID: j.ScheduleID, DedupScope: j.DedupScope, ResumeToken: j.ResumeToken,
		Progress: runner.Progress{Done: j.ProgressDone, Total: j.ProgressTotal, Label: j.ProgressLabel},
	}
	_ = json.Unmarshal([]byte(j.ParamsJson), &v.Params)
	_ = json.Unmarshal([]byte(j.OptionsJson), &v.Options)
	if j.OutRoot != "" {
		v.Out = &OutView{Root: j.OutRoot, BaseRel: j.OutBaseRel, Rel: j.OutRel, Path: j.OutPath}
	}
	if t, ok := s.Tools.Get(j.ToolSlug); ok {
		if t.Manifest != nil && t.Manifest.Title != "" {
			v.ToolTitle = t.Manifest.Title
		}
		v.Resumable = j.ResumeToken != "" && runner.IsFinal(j.Status) && t.Valid() && t.Manifest.Resume != nil
	}
	if j.StartedAt != nil {
		end := time.Now().UnixMilli()
		if j.FinishedAt != nil {
			end = *j.FinishedAt
		}
		d := end - *j.StartedAt
		v.DurationMS = &d
	}
	if j.Status == runner.StatusRunning && s.Runner != nil {
		if p, ok := s.Runner.LiveProgress(j.ID); ok {
			v.Progress = p
		}
	}
	if n, err := s.Store.CountJobFiles(ctx, j.ID); err == nil {
		v.Files = n
	}
	if j.LogPath != "" {
		if st, err := os.Stat(j.LogPath); err == nil {
			v.LogSize = st.Size()
		}
	}
	return v
}

// Get returns one job view.
func (s *Service) Get(ctx context.Context, id int64) (View, error) {
	j, err := s.Store.GetJob(ctx, id)
	if err != nil {
		return View{}, err
	}
	return s.ToView(ctx, j), nil
}

// ListFilter filters the history.
type ListFilter struct {
	Tool    string
	Status  []string
	Q       string
	From    *time.Time
	To      *time.Time
	Page    int
	PerPage int
}

// ListResult is one page of history.
type ListResult struct {
	Jobs    []View `json:"jobs"`
	Total   int64  `json:"total"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
}

// List searches the job history. q matches parameter values and produced file names.
func (s *Service) List(ctx context.Context, f ListFilter) (ListResult, error) {
	if f.PerPage <= 0 || f.PerPage > 200 {
		f.PerPage = 25
	}
	if f.Page <= 0 {
		f.Page = 1
	}
	var where []string
	var args []any
	if f.Tool != "" {
		where = append(where, "j.tool_slug = ?")
		args = append(args, f.Tool)
	}
	if len(f.Status) > 0 {
		where = append(where, "j.status IN (?"+strings.Repeat(",?", len(f.Status)-1)+")")
		for _, st := range f.Status {
			args = append(args, st)
		}
	}
	if f.From != nil {
		where = append(where, "j.created_at >= ?")
		args = append(args, f.From.UnixMilli())
	}
	if f.To != nil {
		where = append(where, "j.created_at < ?")
		args = append(args, f.To.UnixMilli())
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		like := "%" + escapeLike(q) + "%"
		where = append(where, `(j.params_json LIKE ? ESCAPE '\' OR j.out_rel LIKE ? ESCAPE '\' OR j.tool_slug LIKE ? ESCAPE '\'
			OR EXISTS (SELECT 1 FROM job_files f WHERE f.job_id = j.id AND f.path LIKE ? ESCAPE '\'))`)
		args = append(args, like, like, like, like)
	}
	cond := ""
	if len(where) > 0 {
		cond = "WHERE " + strings.Join(where, " AND ")
	}
	var total int64
	if err := s.Store.DB.QueryRowContext(ctx, "SELECT count(*) FROM jobs j "+cond, args...).Scan(&total); err != nil {
		return ListResult{}, err
	}
	q := `SELECT id, tool_slug, tool_version_hash, params_json, out_root, out_base_rel, out_rel, out_path, status, exit_code,
		error, created_at, started_at, finished_at, log_path, resume_token, parent_job_id, trigger, dedup_scope,
		options_json, progress_done, progress_total, progress_label, schedule_id FROM jobs j ` + cond + ` ORDER BY j.id DESC LIMIT ? OFFSET ?`
	rows, err := s.Store.DB.QueryContext(ctx, q, append(args, f.PerPage, (f.Page-1)*f.PerPage)...)
	if err != nil {
		return ListResult{}, err
	}
	var list []db.Job
	for rows.Next() {
		var j db.Job
		if err := rows.Scan(&j.ID, &j.ToolSlug, &j.ToolVersionHash, &j.ParamsJson, &j.OutRoot, &j.OutBaseRel, &j.OutRel,
			&j.OutPath, &j.Status, &j.ExitCode, &j.Error, &j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.LogPath,
			&j.ResumeToken, &j.ParentJobID, &j.Trigger, &j.DedupScope, &j.OptionsJson, &j.ProgressDone,
			&j.ProgressTotal, &j.ProgressLabel, &j.ScheduleID); err != nil {
			_ = rows.Close()
			return ListResult{}, err
		}
		list = append(list, j)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ListResult{}, err
	}
	_ = rows.Close()
	out := ListResult{Jobs: make([]View, 0, len(list)), Total: total, Page: f.Page, PerPage: f.PerPage}
	for _, j := range list {
		out.Jobs = append(out.Jobs, s.ToView(ctx, j))
	}
	return out, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// IsNotFound reports a missing job.
func IsNotFound(err error) bool { return errors.Is(err, sql.ErrNoRows) }
