package runner

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

type env struct {
	t      *testing.T
	st     *store.Store
	reg    *tools.Registry
	runner *Runner
	hub    *Hub
	data   string
	work   string
	cancel context.CancelFunc
	done   chan struct{}
}

type testHook struct{ prepared, finished chan string }

func (h *testHook) Prepare(_ context.Context, e *Exec) error {
	e.Env = append(e.Env, "CT_SECRET_TOKEN=hunter2-secret-value")
	e.Masks = append(e.Masks, "hunter2-secret-value")
	if h.prepared != nil {
		h.prepared <- e.Tool.Slug
	}
	return nil
}

func (h *testHook) Finish(_ context.Context, e *Exec, r Result) {
	if h.finished != nil {
		h.finished <- r.Status
	}
}

func newEnv(t *testing.T, maxConc int, toolsSpec map[string][2]string) *env {
	t.Helper()
	tmp := t.TempDir()
	userDir := filepath.Join(tmp, "tools")
	for slug, spec := range toolsSpec {
		d := filepath.Join(userDir, slug)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := fmt.Sprintf("schema: 1\nslug: %s\ntitle: %s\nentrypoint: run.sh\n%s", slug, slug, spec[0])
		if err := os.WriteFile(filepath.Join(d, "tool.yaml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "run.sh"), []byte("#!/usr/bin/env bash\n"+spec[1]), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := tools.NewRegistry("", userDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tl := range reg.List() {
		if !tl.Valid() {
			t.Fatalf("tool %s invalid: %s", tl.Slug, tl.Error)
		}
	}
	data := filepath.Join(tmp, "data")
	if err := os.MkdirAll(filepath.Join(data, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	roots, _ := fsroots.New(data)
	st, err := store.Open(context.Background(), filepath.Join(tmp, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	logs := filepath.Join(tmp, "logs")
	_ = os.MkdirAll(logs, 0o755)
	hub := NewHub()
	work := filepath.Join(tmp, "work")
	r := New(Options{
		Store: st, Tools: reg, Roots: roots, Hub: hub,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		LogsDir: logs, WorkRoot: work, MaxConcurrent: maxConc,
		Hooks: []Hook{&testHook{}},
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Start(ctx); close(done) }()
	e := &env{t: t, st: st, reg: reg, runner: r, hub: hub, data: data, work: work, cancel: cancel, done: done}
	t.Cleanup(func() { cancel(); <-done })
	return e
}

func (e *env) enqueue(slug, params, outRel string) int64 {
	e.t.Helper()
	root := ""
	if outRel != "-" {
		root = "media"
	} else {
		outRel = ""
	}
	j, err := e.st.CreateJob(context.Background(), db.CreateJobParams{
		ToolSlug: slug, ParamsJson: params, OutRoot: root, OutRel: outRel,
		CreatedAt: store.Now(), Trigger: "manual", DedupScope: "off", OptionsJson: "{}",
	})
	if err != nil {
		e.t.Fatal(err)
	}
	e.runner.Wake()
	return j.ID
}

func (e *env) wait(id int64, timeout time.Duration) db.Job {
	e.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		j, err := e.st.GetJob(context.Background(), id)
		if err != nil {
			e.t.Fatal(err)
		}
		if IsFinal(j.Status) {
			return j
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatalf("job %d did not finish", id)
	return db.Job{}
}

func (e *env) waitStatus(id int64, status string) {
	e.t.Helper()
	for range 250 {
		j, _ := e.st.GetJob(context.Background(), id)
		if j.Status == status {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatalf("job %d never reached %s", id, status)
}

func (e *env) log(id int64) string {
	b, _ := os.ReadFile(e.runner.LogPath(id))
	return string(b)
}

func TestExitCodesAndEnv(t *testing.T) {
	e := newEnv(t, 3, map[string][2]string{
		"ok": {"params: [{name: msg}, {name: args, type: args}, {name: flag, type: bool}]\noutput: {required: true}\n", `
echo "msg=$CT_PARAM_MSG flag=[$CT_PARAM_FLAG] job=$CT_JOB_ID tool=$CT_TOOL"
echo "pwd=$PWD out=$CT_OUT_DIR"
printf 'argc=%d' "$#"; printf ' <%s>' "$@"; echo
echo "secret=$CT_SECRET_TOKEN"
test -f "$CT_PARAMS_JSON" && echo params-json-ok
test -d "$CT_WORK_DIR" && echo workdir-ok
env | grep -c '^CT_PASSWORD' || true
read -r x && echo "stdin had data" || echo "stdin is empty"
echo partial-line-without-newline`},
		"fail":    {"", "echo failing >&2; exit 3"},
		"tmpfail": {"", "echo rate limited; exit 75"},
		"signal":  {"", "kill -9 $$"},
	})
	t.Setenv("CT_PASSWORD", "should-not-leak")
	id := e.enqueue("ok", `{"msg":"hello","args":"--a 'b c' $HOME","flag":true}`, "sub/dir")
	j := e.wait(id, 10*time.Second)
	if j.Status != StatusSucceeded || *j.ExitCode != 0 {
		t.Fatalf("status %s exit %v err %q\n%s", j.Status, j.ExitCode, j.Error, e.log(id))
	}
	log := e.log(id)
	out := filepath.Join(e.data, "media", "sub", "dir")
	for _, want := range []string{
		"msg=hello flag=[1] job=1 tool=ok",
		"pwd=" + out + " out=" + out,
		"argc=3 <--a> <b c> <$HOME>",
		"secret=****",
		"params-json-ok", "workdir-ok",
		"\n0\n", // no CT_PASSWORD in the environment
		"stdin is empty",
		"partial-line-without-newline",
		"exit code 0 → succeeded",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log missing %q:\n%s", want, log)
		}
	}
	if strings.Contains(log, "hunter2-secret-value") {
		t.Error("secret leaked into the log")
	}
	if _, err := os.Stat(filepath.Join(e.work, "job-1")); !os.IsNotExist(err) {
		t.Error("work dir not removed")
	}

	for slug, want := range map[string]struct {
		status string
		code   int64
	}{
		"fail":    {StatusFailed, 3},
		"tmpfail": {StatusStoppedResumable, 75},
		"signal":  {StatusFailed, 128 + int64(syscall.SIGKILL)},
	} {
		id := e.enqueue(slug, "{}", "-")
		j := e.wait(id, 10*time.Second)
		if j.Status != want.status || *j.ExitCode != want.code {
			t.Errorf("%s: status %s exit %d, want %s %d", slug, j.Status, *j.ExitCode, want.status, want.code)
		}
	}
}

func TestLanesAndConcurrency(t *testing.T) {
	script := `echo start $(date +%s%N); sleep 0.4; echo end $(date +%s%N)`
	e := newEnv(t, 2, map[string][2]string{
		"a1": {"lane: shared\n", script},
		"a2": {"lane: shared\n", script},
		"b":  {"", script},
		"c":  {"", script},
	})
	ids := []int64{e.enqueue("a1", "{}", "-"), e.enqueue("a2", "{}", "-"), e.enqueue("b", "{}", "-"), e.enqueue("c", "{}", "-")}
	type span struct{ start, end int64 }
	spans := map[int64]span{}
	for _, id := range ids {
		j := e.wait(id, 15*time.Second)
		if j.Status != StatusSucceeded {
			t.Fatalf("job %d: %s", id, j.Status)
		}
		var s span
		for _, l := range strings.Split(e.log(id), "\n") {
			_, _ = fmt.Sscanf(l, "start %d", &s.start)
			_, _ = fmt.Sscanf(l, "end %d", &s.end)
		}
		spans[id] = s
	}
	overlap := func(a, b span) bool { return a.start < b.end && b.start < a.end }
	if overlap(spans[ids[0]], spans[ids[1]]) {
		t.Error("jobs in the same lane overlapped")
	}
	// never more than 2 at once
	for _, x := range spans {
		n := 0
		for _, y := range spans {
			if y.start <= x.start && x.start < y.end {
				n++
			}
		}
		if n > 2 {
			t.Errorf("%d jobs running at once", n)
		}
	}
}

func TestCancelKillsProcessGroup(t *testing.T) {
	old := KillGrace
	KillGrace = 500 * time.Millisecond
	t.Cleanup(func() { KillGrace = old })
	e := newEnv(t, 2, map[string][2]string{
		// The child ignores SIGTERM, so it needs the SIGKILL that follows.
		"stubborn": {"", `bash -c 'trap "" TERM; echo $$ > "$CT_OUT_DIR/child.pid"; while true; do sleep 0.1; done' &
echo started; wait`},
	})
	id := e.enqueue("stubborn", "{}", "c")
	pidFile := filepath.Join(e.data, "media", "c", "child.pid")
	var pid int
	for range 200 {
		if b, err := os.ReadFile(pidFile); err == nil && len(b) > 0 {
			_, _ = fmt.Sscanf(string(b), "%d", &pid)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("child did not start")
	}
	if err := e.runner.Cancel(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	j := e.wait(id, 10*time.Second)
	if j.Status != StatusCancelled {
		t.Fatalf("status %s", j.Status)
	}
	time.Sleep(100 * time.Millisecond)
	if err := syscall.Kill(pid, 0); err == nil {
		t.Fatalf("child %d survived cancellation", pid)
	}
	if err := e.runner.Cancel(context.Background(), id); err != ErrNotRunning {
		t.Errorf("cancel finished job: %v", err)
	}
}

func TestCancelQueued(t *testing.T) {
	e := newEnv(t, 1, map[string][2]string{"slow": {"", "sleep 5"}})
	first := e.enqueue("slow", "{}", "-")
	e.waitStatus(first, StatusRunning)
	second := e.enqueue("slow", "{}", "-")
	if err := e.runner.Cancel(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	if j, _ := e.st.GetJob(context.Background(), second); j.Status != StatusCancelled {
		t.Fatalf("queued job: %s", j.Status)
	}
	_ = e.runner.Cancel(context.Background(), first)
	e.wait(first, 15*time.Second)
}

func TestTimeout(t *testing.T) {
	old := KillGrace
	KillGrace = 200 * time.Millisecond
	t.Cleanup(func() { KillGrace = old })
	e := newEnv(t, 1, map[string][2]string{"hang": {"timeout: 300ms\n", "sleep 30"}})
	j := e.wait(e.enqueue("hang", "{}", "-"), 10*time.Second)
	if j.Status != StatusFailed || !strings.Contains(j.Error, "timed out") {
		t.Fatalf("%s %q", j.Status, j.Error)
	}
}

func TestMarkersAndResume(t *testing.T) {
	e := newEnv(t, 1, map[string][2]string{
		"marks": {"resume: {pattern: '-o cursor=(?P<token>[^\\s'']+)', param: resume_cursor}\nparams: [{name: resume_cursor}]\noutput: {required: true}\n", `
echo "cursor was [$CT_PARAM_RESUME_CURSOR]"
echo data > a.jpg
echo '::ct::file a.jpg'
echo '::ct::progress 3/10 posts'
echo '::ct::warn careful'
printf 'progress\r50%%\r100%%\n'
echo "Use '-o cursor=QVFabc:123' to continue"
exit 75`},
		"explicit": {"", "echo '::ct::resume tok-1'; echo '::ct::resume tok-2'; exit 75"},
	})
	sub, unsub := e.hub.Subscribe(1)
	defer unsub()
	id := e.enqueue("marks", `{"resume_cursor":"prev"}`, "m")
	j := e.wait(id, 10*time.Second)
	if j.Status != StatusStoppedResumable || j.ResumeToken != "QVFabc:123" {
		t.Fatalf("status %s token %q\n%s", j.Status, j.ResumeToken, e.log(id))
	}
	if j.ProgressDone != 3 || j.ProgressTotal != 10 || j.ProgressLabel != "posts" {
		t.Errorf("progress: %d/%d %q", j.ProgressDone, j.ProgressTotal, j.ProgressLabel)
	}
	files, _ := e.st.ListJobFiles(context.Background(), id)
	if len(files) != 1 || files[0].Path != "a.jpg" || files[0].Size != 5 {
		t.Errorf("files: %+v", files)
	}
	if !strings.Contains(e.log(id), "cursor was [prev]") {
		t.Error("resume param not passed")
	}
	seen := map[string]bool{}
	timeout := time.After(2 * time.Second)
	for !seen["end"] {
		select {
		case ev, ok := <-sub:
			if !ok {
				t.Fatal("subscription closed")
			}
			seen[ev.Type] = true
		case <-timeout:
			t.Fatalf("events seen: %v", seen)
		}
	}
	for _, typ := range []string{"log", "status", "progress", "file", "warn", "end"} {
		if !seen[typ] {
			t.Errorf("no %s event", typ)
		}
	}
	j2 := e.wait(e.enqueue("explicit", "{}", "-"), 10*time.Second)
	if j2.ResumeToken != "tok-2" {
		t.Errorf("explicit resume token %q", j2.ResumeToken)
	}
}

func TestPTY(t *testing.T) {
	e := newEnv(t, 1, map[string][2]string{"tty": {"tty: true\n", `if [ -t 1 ]; then echo "is a tty"; else echo "not a tty"; fi; echo "TERM=$TERM"`}})
	j := e.wait(e.enqueue("tty", "{}", "-"), 10*time.Second)
	if j.Status != StatusSucceeded || !strings.Contains(e.log(j.ID), "is a tty") || !strings.Contains(e.log(j.ID), "TERM=xterm-256color") {
		t.Fatalf("%s\n%s", j.Status, e.log(j.ID))
	}
}

func TestInvalidToolFailsJob(t *testing.T) {
	e := newEnv(t, 1, map[string][2]string{"ok": {"", "true"}})
	j := e.wait(e.enqueue("missing-tool", "{}", "-"), 5*time.Second)
	if j.Status != StatusFailed || !strings.Contains(j.Error, "tool not found") {
		t.Fatalf("%s %q", j.Status, j.Error)
	}
}

func TestInterruptedJobsFailOnStart(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(tmp, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	j, _ := st.CreateJob(context.Background(), db.CreateJobParams{ToolSlug: "x", CreatedAt: 1, Trigger: "manual", ParamsJson: "{}", OptionsJson: "{}"})
	_ = st.StartJob(context.Background(), db.StartJobParams{StartedAt: ptr(int64(2)), LogPath: "", ID: j.ID})
	reg, _ := tools.NewRegistry("", "")
	r := New(Options{Store: st, Tools: reg, Hub: NewHub(), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	r.Start(ctx)
	got, _ := st.GetJob(context.Background(), j.ID)
	if got.Status != StatusFailed || !strings.Contains(got.Error, "interrupted") {
		t.Fatalf("%s %q", got.Status, got.Error)
	}
}
