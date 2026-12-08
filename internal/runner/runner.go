// Package runner executes jobs: a persistent queue with per-tool lanes and a
// global concurrency cap, process groups (or a pty), log capture with secret
// masking, ::ct:: markers, exit-code mapping, cancellation and hooks.
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// Job statuses.
const (
	StatusQueued           = "queued"
	StatusRunning          = "running"
	StatusSucceeded        = "succeeded"
	StatusFailed           = "failed"
	StatusCancelled        = "cancelled"
	StatusStoppedResumable = "stopped-resumable"
)

// ExitTempFail (EX_TEMPFAIL) means "stopped, can be resumed".
const ExitTempFail = 75

// KillGrace is how long a cancelled process group gets between SIGTERM and SIGKILL.
var KillGrace = 10 * time.Second

// IsFinal reports whether status is terminal.
func IsFinal(status string) bool {
	return status != StatusQueued && status != StatusRunning
}

// Exec is the prepared execution of one job, handed to hooks.
type Exec struct {
	Job     db.Job
	Tool    *tools.Tool
	Values  tools.Values
	WorkDir string
	OutDir  string   // "" when the tool has no output folder
	Env     []string // hooks may append
	Masks   []string // secret values hooks want masked in the log
	Log     func(format string, args ...any)
}

// Result is the outcome passed to Finish hooks.
type Result struct {
	Status   string
	ExitCode int
	Err      string
}

// Hook runs around every job.
type Hook interface {
	// Prepare runs before the process starts. An error fails the job.
	Prepare(ctx context.Context, e *Exec) error
	// Finish runs after the process exited (also after a failed Prepare).
	Finish(ctx context.Context, e *Exec, r Result)
}

// Options configure the runner.
type Options struct {
	Store         *store.Store
	Tools         *tools.Registry
	Roots         *fsroots.Roots
	Hub           *Hub
	Logger        *slog.Logger
	LogsDir       string
	WorkRoot      string
	MaxConcurrent int
	BaseEnv       func() []string // environment every tool gets (PATH, HOME, ...)
	Hooks         []Hook
}

// Runner is the job queue and executor.
type Runner struct {
	o       Options
	wake    chan struct{}
	mu      sync.Mutex
	running map[int64]*runningJob
	wg      sync.WaitGroup
	stopped bool
}

type runningJob struct {
	id        int64
	lane      string
	proc      *process
	mu        sync.Mutex
	cancelled bool
	timedOut  bool
	shutdown  bool
	progress  Progress
	resume    string
	killTimer *time.Timer
}

// New creates a runner. Call Start to begin dispatching.
func New(o Options) *Runner {
	if o.MaxConcurrent < 1 {
		o.MaxConcurrent = 1
	}
	if o.BaseEnv == nil {
		o.BaseEnv = DefaultBaseEnv
	}
	return &Runner{o: o, wake: make(chan struct{}, 1), running: map[int64]*runningJob{}}
}

// Start marks jobs left running by a previous process as failed and starts
// the dispatcher. It returns when ctx is cancelled and all jobs have stopped.
func (r *Runner) Start(ctx context.Context) {
	if n, err := r.o.Store.FailInterruptedJobs(ctx, ptr(store.Now())); err != nil {
		r.o.Logger.Error("fail interrupted jobs", "err", err)
	} else if n > 0 {
		r.o.Logger.Warn("marked jobs interrupted by a restart as failed", "count", n)
	}
	r.Wake()
	for {
		r.dispatch(ctx)
		select {
		case <-ctx.Done():
			r.shutdown()
			return
		case <-r.wake:
		case <-time.After(5 * time.Second):
		}
	}
}

// Wake asks the dispatcher to look at the queue now.
func (r *Runner) Wake() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *Runner) dispatch(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	queued, err := r.o.Store.ListJobsByStatus(ctx, StatusQueued)
	if err != nil {
		r.o.Logger.Error("list queued jobs", "err", err)
		return
	}
	for _, j := range queued {
		r.mu.Lock()
		if r.stopped || len(r.running) >= r.o.MaxConcurrent {
			r.mu.Unlock()
			return
		}
		t, ok := r.o.Tools.Get(j.ToolSlug)
		if !ok || !t.Valid() {
			r.mu.Unlock()
			reason := "tool not found"
			if ok {
				reason = "tool is invalid: " + t.Error
			}
			r.failBeforeStart(ctx, j, reason)
			continue
		}
		lane := t.Manifest.LaneName()
		busy := false
		for _, rj := range r.running {
			if rj.lane == lane {
				busy = true
				break
			}
		}
		if busy {
			r.mu.Unlock()
			continue
		}
		rj := &runningJob{id: j.ID, lane: lane}
		r.running[j.ID] = rj
		r.wg.Add(1)
		r.mu.Unlock()
		go func(j db.Job) {
			defer r.wg.Done()
			r.execute(context.WithoutCancel(ctx), j, t, rj)
			r.mu.Lock()
			delete(r.running, j.ID)
			r.mu.Unlock()
			r.Wake()
		}(j)
	}
}

func (r *Runner) failBeforeStart(ctx context.Context, j db.Job, reason string) {
	now := store.Now()
	code := int64(-1)
	if err := r.o.Store.FinishJob(ctx, db.FinishJobParams{
		Status: StatusFailed, ExitCode: &code, Error: reason, FinishedAt: &now, ID: j.ID,
	}); err != nil {
		r.o.Logger.Error("finish job", "job", j.ID, "err", err)
	}
	r.publishStatus(ctx, j.ID)
	r.o.Hub.Publish(Event{Type: "end", JobID: j.ID})
}

// Cancel stops a queued or running job.
func (r *Runner) Cancel(ctx context.Context, id int64) error {
	n, err := r.o.Store.CancelQueuedJob(ctx, db.CancelQueuedJobParams{FinishedAt: ptr(store.Now()), ID: id})
	if err != nil {
		return err
	}
	if n > 0 {
		r.publishStatus(ctx, id)
		r.o.Hub.Publish(Event{Type: "end", JobID: id})
		return nil
	}
	r.mu.Lock()
	rj := r.running[id]
	r.mu.Unlock()
	if rj == nil {
		return ErrNotRunning
	}
	rj.stop(func(rj *runningJob) { rj.cancelled = true })
	return nil
}

// ErrNotRunning is returned by Cancel for finished jobs.
var ErrNotRunning = errors.New("job is not queued or running")

// stop sends SIGTERM to the group and schedules SIGKILL.
func (rj *runningJob) stop(mark func(*runningJob)) {
	rj.mu.Lock()
	defer rj.mu.Unlock()
	mark(rj)
	if rj.proc == nil || rj.killTimer != nil {
		return
	}
	_ = rj.proc.signal(syscall.SIGTERM)
	p := rj.proc
	rj.killTimer = time.AfterFunc(KillGrace, func() { _ = p.signal(syscall.SIGKILL) })
}

// LiveProgress returns the in-memory progress of a running job.
func (r *Runner) LiveProgress(id int64) (Progress, bool) {
	r.mu.Lock()
	rj := r.running[id]
	r.mu.Unlock()
	if rj == nil {
		return Progress{}, false
	}
	rj.mu.Lock()
	defer rj.mu.Unlock()
	return rj.progress, true
}

// RunningCount returns the number of running jobs.
func (r *Runner) RunningCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.running)
}

func (r *Runner) shutdown() {
	r.mu.Lock()
	r.stopped = true
	for _, rj := range r.running {
		rj.stop(func(rj *runningJob) { rj.shutdown = true })
	}
	r.mu.Unlock()
	r.wg.Wait()
}

func ptr[T any](v T) *T { return &v }

// LogPath returns the log file of a job.
func (r *Runner) LogPath(id int64) string {
	return filepath.Join(r.o.LogsDir, fmt.Sprintf("%d.log", id))
}

func (r *Runner) execute(ctx context.Context, j db.Job, t *tools.Tool, rj *runningJob) {
	log := r.o.Logger.With("job", j.ID, "tool", t.Slug)
	logPath := r.LogPath(j.ID)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		r.failBeforeStart(ctx, j, "cannot open log file: "+err.Error())
		return
	}
	defer func() { _ = logFile.Close() }()
	var offset int64
	if st, err := logFile.Stat(); err == nil {
		offset = st.Size()
	}
	now := store.Now()
	if err := r.o.Store.StartJob(ctx, db.StartJobParams{StartedAt: &now, LogPath: logPath, ID: j.ID}); err != nil {
		log.Error("start job", "err", err)
		return
	}
	j.Status, j.StartedAt, j.LogPath = StatusRunning, &now, logPath
	r.publishStatus(ctx, j.ID)
	log.Info("job started")

	m := t.Manifest
	masks := []string{}
	maskFn := func(s string) string { return s }
	var lastProgressWrite time.Time
	resumeRe := m.ResumeRegexp()
	var outDir string

	capt := newCapture(logFile, offset, func(s string) string { return maskFn(s) },
		func(off int64, text string) {
			r.o.Hub.Publish(Event{Type: "log", JobID: j.ID, Offset: off, Data: LogChunk{Offset: off, Text: text}})
		},
		func(line string) {
			if resumeRe != nil {
				if mm := resumeRe.FindStringSubmatch(line); mm != nil {
					rj.mu.Lock()
					rj.resume = mm[resumeRe.SubexpIndex("token")]
					rj.mu.Unlock()
				}
			}
			mk, ok := ParseMarker(line)
			if !ok {
				return
			}
			switch mk.Kind {
			case "file":
				r.recordFile(ctx, j.ID, outDir, mk.Arg)
			case "progress":
				p := Progress{Done: mk.Done, Total: mk.Total, Label: mk.Label}
				rj.mu.Lock()
				rj.progress = p
				rj.mu.Unlock()
				r.o.Hub.Publish(Event{Type: "progress", JobID: j.ID, Data: p})
				if time.Since(lastProgressWrite) > time.Second {
					lastProgressWrite = time.Now()
					_ = r.o.Store.UpdateJobProgress(ctx, db.UpdateJobProgressParams{
						ProgressDone: p.Done, ProgressTotal: p.Total, ProgressLabel: p.Label, ID: j.ID})
				}
			case "resume":
				rj.mu.Lock()
				rj.resume = mk.Arg
				rj.mu.Unlock()
			case "warn":
				r.o.Hub.Publish(Event{Type: "warn", JobID: j.ID, Data: mk.Arg})
			}
		})

	ex := &Exec{
		Job: j, Tool: t,
		WorkDir: filepath.Join(r.o.WorkRoot, fmt.Sprintf("job-%d", j.ID)),
		Log:     func(format string, args ...any) { capt.System(fmt.Sprintf(format, args...)) },
	}
	res := Result{Status: StatusFailed, ExitCode: -1}
	prepared := []Hook{}
	defer func() {
		capt.Close()
		for i := len(prepared) - 1; i >= 0; i-- {
			prepared[i].Finish(ctx, ex, res)
		}
		if err := os.RemoveAll(ex.WorkDir); err != nil {
			log.Warn("remove work dir", "err", err)
		}
		rj.mu.Lock()
		p, token := rj.progress, rj.resume
		rj.mu.Unlock()
		fin := store.Now()
		code := int64(res.ExitCode)
		if err := r.o.Store.FinishJob(ctx, db.FinishJobParams{
			Status: res.Status, ExitCode: &code, Error: res.Err, FinishedAt: &fin, ResumeToken: token,
			ProgressDone: p.Done, ProgressTotal: p.Total, ProgressLabel: p.Label, ID: j.ID,
		}); err != nil {
			log.Error("finish job", "err", err)
		}
		r.publishStatus(ctx, j.ID)
		r.o.Hub.Publish(Event{Type: "end", JobID: j.ID})
		log.Info("job finished", "status", res.Status, "exit", res.ExitCode)
	}()

	fail := func(format string, args ...any) {
		res.Err = fmt.Sprintf(format, args...)
		capt.System("error: " + res.Err)
	}

	if err := os.MkdirAll(ex.WorkDir, 0o700); err != nil {
		fail("create work dir: %v", err)
		return
	}
	values, err := m.DecodeValues([]byte(j.ParamsJson))
	if err != nil {
		fail("parameters no longer match the tool's manifest: %v", err)
		return
	}
	for name, v := range values {
		if f, ok := v.(tools.FolderValue); ok {
			p, err := r.o.Roots.Resolve(f.Root, f.Rel)
			if err != nil {
				fail("param %s: %v", name, err)
				return
			}
			f.Path = p
			values[name] = f
		}
	}
	ex.Values = values
	if j.OutRoot != "" {
		outDir, err = r.o.Roots.EnsureDir(j.OutRoot, j.OutRel)
		if err != nil {
			fail("output folder %s/%s: %v", j.OutRoot, j.OutRel, err)
			return
		}
	}
	ex.OutDir = outDir

	paramsJSON, err := m.ParamsJSON(values)
	if err != nil {
		fail("encode params: %v", err)
		return
	}
	paramsPath := filepath.Join(ex.WorkDir, "params.json")
	if err := os.WriteFile(paramsPath, paramsJSON, 0o600); err != nil {
		fail("write params: %v", err)
		return
	}
	paramEnv, extraArgs, err := m.Env(values)
	if err != nil {
		fail("%v", err)
		return
	}
	dryRun := ""
	if b, ok := values["dry_run"].(bool); ok && b {
		dryRun = "1"
	}
	ex.Env = append(ex.Env, paramEnv...)
	ex.Env = append(ex.Env,
		"CT_JOB_ID="+fmt.Sprint(j.ID),
		"CT_TOOL="+t.Slug,
		"CT_OUT_DIR="+outDir,
		"CT_WORK_DIR="+ex.WorkDir,
		"CT_PARAMS_JSON="+paramsPath,
		"CT_DEDUP_SCOPE="+j.DedupScope,
		"CT_DRY_RUN="+dryRun,
	)

	for _, h := range r.o.Hooks {
		prepared = append(prepared, h)
		if err := h.Prepare(ctx, ex); err != nil {
			maskFn = NewMasker(append(masks, ex.Masks...))
			fail("%v", err)
			return
		}
	}
	maskFn = NewMasker(append(masks, ex.Masks...))

	argv := append([]string{t.EntrypointPath()}, extraArgs...)
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:noctx // lifetime is managed via process-group signals
	cmd.Dir = outDir
	if cmd.Dir == "" {
		cmd.Dir = ex.WorkDir
	}
	cmd.Env = mergeEnv(r.o.BaseEnv(), ex.Env, m.TTY)

	where := outDir
	if where == "" {
		where = "(no output folder)"
	}
	capt.System(fmt.Sprintf("running %s (%s) in %s", t.Slug, shellQuote(argv[1:]), where))

	proc, err := startProcess(cmd, m.TTY)
	if err != nil {
		fail("start %s: %v", m.Entrypoint, err)
		return
	}
	rj.mu.Lock()
	rj.proc = proc
	stopNow := rj.cancelled || rj.shutdown
	rj.mu.Unlock()
	if stopNow {
		rj.stop(func(*runningJob) {})
	}

	var timeoutTimer *time.Timer
	if d := m.TimeoutDuration(); d > 0 {
		timeoutTimer = time.AfterFunc(d, func() { rj.stop(func(rj *runningJob) { rj.timedOut = true }) })
	}

	copyDone := make(chan struct{})
	go func() {
		defer close(copyDone)
		_, _ = io.Copy(capt, proc.output)
	}()
	idle := time.NewTicker(250 * time.Millisecond)
	waitErr := make(chan error, 1)
	go func() { waitErr <- cmd.Wait() }()
	var werr error
loop:
	for {
		select {
		case werr = <-waitErr:
			break loop
		case <-idle.C:
			capt.FlushIdle(200 * time.Millisecond)
		}
	}
	idle.Stop()
	if timeoutTimer != nil {
		timeoutTimer.Stop()
	}
	// Give background processes that still hold the output open a moment.
	select {
	case <-copyDone:
	case <-time.After(2 * time.Second):
		_ = proc.output.Close()
		<-copyDone
	}
	_ = proc.output.Close()
	rj.mu.Lock()
	if rj.killTimer != nil {
		rj.killTimer.Stop()
	}
	cancelled, timedOut, shutdown := rj.cancelled, rj.timedOut, rj.shutdown
	rj.mu.Unlock()
	// Make sure nothing of the group survives.
	_ = proc.signal(syscall.SIGKILL)

	res.ExitCode = exitCode(werr, cmd.ProcessState)
	switch {
	case cancelled:
		res.Status, res.Err = StatusCancelled, "cancelled"
	case timedOut:
		res.Status, res.Err = StatusFailed, fmt.Sprintf("timed out after %s", m.TimeoutDuration())
	case shutdown:
		res.Status, res.Err = StatusFailed, "interrupted: the server shut down"
	case res.ExitCode == 0:
		res.Status = StatusSucceeded
	case res.ExitCode == ExitTempFail:
		res.Status = StatusStoppedResumable
	default:
		res.Status = StatusFailed
	}
	msg := fmt.Sprintf("exit code %d → %s", res.ExitCode, res.Status)
	if res.Err != "" && res.Err != res.Status {
		msg += " (" + res.Err + ")"
	}
	capt.System(msg)
}

func (r *Runner) recordFile(ctx context.Context, jobID int64, outDir, p string) {
	abs := p
	if !filepath.IsAbs(abs) {
		base := outDir
		if base == "" {
			return
		}
		abs = filepath.Join(base, p)
	}
	abs = filepath.Clean(abs)
	var size int64
	if st, err := os.Stat(abs); err == nil {
		size = st.Size()
	}
	stored := abs
	if outDir != "" {
		if rel, err := filepath.Rel(outDir, abs); err == nil && !strings.HasPrefix(rel, "..") {
			stored = filepath.ToSlash(rel)
		}
	}
	if err := r.o.Store.AddJobFile(ctx, db.AddJobFileParams{JobID: jobID, Path: stored, Size: size, CreatedAt: store.Now()}); err != nil {
		r.o.Logger.Warn("record job file", "job", jobID, "err", err)
		return
	}
	r.o.Hub.Publish(Event{Type: "file", JobID: jobID, Data: map[string]any{"path": stored, "size": size}})
}

func (r *Runner) publishStatus(ctx context.Context, id int64) {
	j, err := r.o.Store.GetJob(ctx, id)
	if err != nil {
		return
	}
	r.o.Hub.Publish(Event{Type: "status", JobID: id, Data: StatusView(j)})
}

// JobStatus is the payload of status events.
type JobStatus struct {
	ID          int64   `json:"id"`
	Tool        string  `json:"tool"`
	Status      string  `json:"status"`
	ExitCode    *int64  `json:"exit_code"`
	Error       string  `json:"error"`
	StartedAt   *string `json:"started_at"`
	FinishedAt  *string `json:"finished_at"`
	ResumeToken bool    `json:"resumable"`
}

// StatusView builds the status payload for a job row.
func StatusView(j db.Job) JobStatus {
	return JobStatus{
		ID: j.ID, Tool: j.ToolSlug, Status: j.Status, ExitCode: j.ExitCode, Error: j.Error,
		StartedAt: msTime(j.StartedAt), FinishedAt: msTime(j.FinishedAt),
		ResumeToken: j.ResumeToken != "",
	}
}

func msTime(ms *int64) *string {
	if ms == nil {
		return nil
	}
	s := time.UnixMilli(*ms).Format(time.RFC3339Nano)
	return &s
}

// DefaultBaseEnv is the process environment minus every CT_* variable (which
// may hold the password or secret key).
func DefaultBaseEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "CT_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// mergeEnv overlays extra on base (later wins) and adds terminal hints.
func mergeEnv(base, extra []string, tty bool) []string {
	m := map[string]string{}
	order := []string{}
	set := func(kv string) {
		k, v, _ := strings.Cut(kv, "=")
		if _, ok := m[k]; !ok {
			order = append(order, k)
		}
		m[k] = v
	}
	for _, kv := range base {
		set(kv)
	}
	set("PYTHONUNBUFFERED=1")
	if tty {
		set("TERM=xterm-256color")
	} else if _, ok := m["TERM"]; !ok {
		set("TERM=dumb")
	}
	for _, kv := range extra {
		set(kv)
	}
	sort.Strings(order)
	out := make([]string, 0, len(order))
	for _, k := range order {
		out = append(out, k+"="+m[k])
	}
	return out
}

func shellQuote(args []string) string {
	if len(args) == 0 {
		return "no arguments"
	}
	q := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\n'\"\\$`*?[]{}()<>|&;#~") {
			q[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		} else {
			q[i] = a
		}
	}
	return strings.Join(q, " ")
}

// MarshalOptions is a helper for options_json.
func MarshalOptions(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
