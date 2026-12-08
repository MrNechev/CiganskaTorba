package scheduler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// fakeJobs records scheduled runs as queued jobs.
type fakeJobs struct {
	st      *store.Store
	created []jobs.CreateRequest
	fail    error
}

func (f *fakeJobs) Validate(context.Context, jobs.CreateRequest) error { return nil }

func (f *fakeJobs) CreateScheduled(ctx context.Context, req jobs.CreateRequest, id int64) (db.Job, error) {
	if f.fail != nil {
		return db.Job{}, f.fail
	}
	f.created = append(f.created, req)
	return f.st.CreateJob(ctx, db.CreateJobParams{ToolSlug: req.Tool, ParamsJson: "{}", CreatedAt: time.Now().UnixMilli(), Trigger: "schedule", OptionsJson: "{}"})
}

func newTest(t *testing.T) (*Service, *fakeJobs, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	reg, _ := tools.NewRegistry("", t.TempDir())
	fj := &fakeJobs{st: st}
	return New(st, fj, reg, slog.New(slog.NewTextHandler(io.Discard, nil))), fj, st
}

func TestParseCron(t *testing.T) {
	for _, ok := range []string{"0 3 * * *", "*/15 * * * *", "0 4 * * 1-5", "@daily", "@hourly", "@every 6h", " @weekly "} {
		if _, err := ParseCron(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "* * * *", "0 0 3 * * *", "every day", "@every 30s", "TZ=UTC 0 3 * * *", "61 * * * *"} {
		if _, err := ParseCron(bad); !errors.Is(err, ErrInvalidCron) {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
	s, _ := ParseCron("30 2 * * *")
	from := time.Date(2026, 3, 1, 12, 0, 0, 0, time.Local)
	if next := s.Next(from); !next.Equal(time.Date(2026, 3, 2, 2, 30, 0, 0, time.Local)) {
		t.Errorf("next: %v", next)
	}
}

func TestFireAndEntries(t *testing.T) {
	s, fj, st := newTest(t)
	ctx := context.Background()
	enabled := false
	sc, err := s.Create(ctx, Input{Tool: "x", Cron: "@daily", Params: map[string]any{"a": "b"}, Out: &jobs.FolderRef{Root: "media", Rel: "x"}, Enabled: &enabled})
	if err != nil {
		t.Fatal(err)
	}
	if s.Active() != 0 || sc.NextRunAt != nil || sc.Name != "x" {
		t.Fatalf("disabled schedule registered: %d %+v", s.Active(), sc)
	}
	if sc, _ = s.SetEnabled(ctx, sc.ID, true); s.Active() != 1 || sc.NextRunAt == nil {
		t.Fatalf("enable: %d %+v", s.Active(), sc)
	}

	// A tick starts a job with the stored request.
	s.fire(sc.ID)
	if len(fj.created) != 1 || fj.created[0].Params["a"] != "b" || fj.created[0].Out.Rel != "x" {
		t.Fatalf("created %+v", fj.created)
	}
	got, _ := s.Get(ctx, sc.ID)
	if got.LastRunJobID == nil || got.LastRunAt == nil || got.LastRunStatus != "queued" {
		t.Fatalf("after fire %+v", got)
	}

	// The next tick while that job is still queued is skipped and recorded.
	s.fire(sc.ID)
	got, _ = s.Get(ctx, sc.ID)
	if len(fj.created) != 1 || !strings.Contains(got.LastError, "still queued") {
		t.Errorf("overlap: %d %q", len(fj.created), got.LastError)
	}

	// Once it finished, the next tick runs again; a start failure is recorded.
	if err := st.FinishJob(ctx, db.FinishJobParams{Status: "succeeded", ID: *got.LastRunJobID, FinishedAt: ptr(time.Now().UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	fj.fail = errors.New("secret missing")
	s.fire(sc.ID)
	got, _ = s.Get(ctx, sc.ID)
	if !strings.Contains(got.LastError, "could not start: secret missing") || got.LastRunStatus != "succeeded" {
		t.Errorf("failure: %+v", got)
	}
	fj.fail = nil
	s.fire(sc.ID)
	if got, _ = s.Get(ctx, sc.ID); len(fj.created) != 2 || got.LastError != "" {
		t.Errorf("second run: %d %+v", len(fj.created), got)
	}

	if err := s.Delete(ctx, sc.ID); err != nil || s.Active() != 0 {
		t.Errorf("delete: %v %d", err, s.Active())
	}
	if err := s.Delete(ctx, sc.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete twice: %v", err)
	}
}

// TestRunLoadsSchedules checks that Run registers the stored schedules and
// stops with the context.
func TestRunLoadsSchedules(t *testing.T) {
	s, _, _ := newTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	for _, c := range []string{"@daily", "@hourly"} {
		if _, err := s.Create(ctx, Input{Tool: "x", Cron: c}); err != nil {
			t.Fatal(err)
		}
	}
	// A fresh service (as after a restart) loads them in Run.
	s2 := New(s.st, s.jobs, s.tools, s.log)
	done := make(chan error)
	go func() { done <- s2.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for s2.Active() != 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s2.Active() != 2 {
		t.Errorf("active %d", s2.Active())
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func ptr[T any](v T) *T { return &v }
