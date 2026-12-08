package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/library"
	"github.com/MrNechev/CiganskaTorba/internal/notify"
	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/scheduler"
	"github.com/MrNechev/CiganskaTorba/internal/secrets"
	"github.com/MrNechev/CiganskaTorba/internal/toolbox"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// newJobEnv is a test env with the tool registry, runner and jobs service.
func newJobEnv(t *testing.T) *testEnv {
	t.Helper()
	var reg *tools.Registry
	var run *runner.Runner
	var hub *runner.Hub
	var svc *jobs.Service
	var sched *scheduler.Service
	var notifier *notify.Notifier
	e := newTestEnv(t, func(a *API) {
		userDir := filepath.Join(a.Config.ConfigDir, "tools")
		var err error
		reg, err = tools.NewRegistry("", userDir)
		if err != nil {
			t.Fatal(err)
		}
		logs := filepath.Join(a.Config.ConfigDir, "logs")
		_ = os.MkdirAll(logs, 0o755)
		sec, err := secrets.New(a.Store, []byte("0123456789abcdef0123456789abcdef"))
		if err != nil {
			t.Fatal(err)
		}
		lib := library.New(a.Store, a.Roots, reg, a.Logger)
		hub = runner.NewHub()
		run = runner.New(runner.Options{
			Store: a.Store, Tools: reg, Roots: a.Roots, Hub: hub, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			LogsDir: logs, WorkRoot: a.Config.WorkDir, MaxConcurrent: 2,
			Hooks: []runner.Hook{&secrets.Hook{Secrets: sec}, &library.Hook{Library: lib}},
		})
		svc = &jobs.Service{Store: a.Store, Tools: reg, Roots: a.Roots, Runner: run, Hub: hub, Secrets: sec}
		sched = scheduler.New(a.Store, svc, reg, a.Logger)
		notifier = &notify.Notifier{Store: a.Store, Jobs: svc, Hub: hub, Logger: a.Logger}
		a.Tools, a.Jobs, a.Runner, a.Hub, a.Secrets, a.Library = reg, svc, run, hub, sec, lib
		a.Scheduler, a.Notifier = sched, notifier
		a.Toolbox = &toolbox.Toolbox{Dir: filepath.Join(a.Config.ConfigDir, "toolbox-overlay")}
		a.toolRoutes()
		a.jobRoutes()
		a.secretRoutes()
		a.libraryRoutes()
		a.scheduleRoutes()
		a.systemRoutes()
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 3)
	go func() { run.Start(ctx); done <- struct{}{} }()
	go func() { _ = sched.Run(ctx); done <- struct{}{} }()
	go func() { notifier.Run(ctx); done <- struct{}{} }()
	t.Cleanup(func() { cancel(); <-done; <-done; <-done })
	return e
}

func (e *testEnv) waitJob(id float64) map[string]any {
	e.t.Helper()
	for range 500 {
		_, j := e.do("GET", fmt.Sprintf("/jobs/%d", int(id)), nil)
		if runner.IsFinal(j["status"].(string)) {
			return j
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatalf("job %v did not finish", id)
	return nil
}

func TestImportRunAndStream(t *testing.T) {
	e := newJobEnv(t)
	e.login()
	script := "#!/usr/bin/env bash\n# hello - greet someone.\n# Usage: hello <name>\necho \"Hello, $1! cwd=$PWD\"\nfor i in 1 2 3; do echo \"line $i\"; done\necho '::ct::progress 3/3 lines'\n"
	resp, tool := e.do("POST", "/tools/import", map[string]string{"name": "Hello", "script": script})
	if resp.StatusCode != 201 || tool["slug"] != "hello" || tool["description"] != "Greet someone." {
		t.Fatalf("import: %d %v", resp.StatusCode, tool)
	}
	// missing shebang
	if resp, _ := e.do("POST", "/tools/import", map[string]string{"name": "x", "script": "echo hi"}); resp.StatusCode != 400 {
		t.Fatalf("no shebang: %d", resp.StatusCode)
	}
	// validation errors are per field
	resp, body := e.do("POST", "/jobs", map[string]any{"tool": "hello", "params": map[string]any{"args": `"unterminated`, "nope": 1}})
	if resp.StatusCode != 400 || body["fields"].(map[string]any)["args"] == nil || body["fields"].(map[string]any)["nope"] == nil {
		t.Fatalf("validation: %d %v", resp.StatusCode, body)
	}
	resp, body = e.do("POST", "/jobs", map[string]any{"tool": "hello", "params": map[string]any{"args": `"World Wide"`}, "out": map[string]string{"root": "media", "rel": "../x"}})
	if resp.StatusCode != 400 || body["fields"].(map[string]any)["_output"] == nil {
		t.Fatalf("escaping output: %d %v", resp.StatusCode, body)
	}
	resp, job := e.do("POST", "/jobs", map[string]any{"tool": "hello", "params": map[string]any{"args": `"World Wide"`}, "out": map[string]string{"root": "media", "rel": "sub/out"}})
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d %v", resp.StatusCode, job)
	}
	id := job["id"].(float64)

	// SSE: read until "end"
	req, _ := http.NewRequestWithContext(context.Background(), "GET", fmt.Sprintf("%s/api/v1/jobs/%d/events", e.srv.URL, int(id)), nil)
	sresp, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sresp.Body.Close() }()
	if ct := sresp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content-type %q", ct)
	}
	var logText strings.Builder
	events := map[string]int{}
	sc := bufio.NewScanner(sresp.Body)
	var event string
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
			events[event]++
		case strings.HasPrefix(line, "data: ") && event == "log":
			var c runner.LogChunk
			_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &c)
			logText.WriteString(c.Text)
		}
		if event == "end" {
			break
		}
	}
	out := logText.String()
	if !strings.Contains(out, "Hello, World Wide! cwd="+filepath.Join(e.data, "media", "sub", "out")) || !strings.Contains(out, "line 3") {
		t.Fatalf("streamed log:\n%s", out)
	}
	if events["end"] != 1 || events["status"] < 1 {
		t.Fatalf("events: %v", events)
	}
	j := e.waitJob(id)
	if j["status"] != "succeeded" || j["progress"].(map[string]any)["done"] != float64(3) {
		t.Fatalf("job: %v", j)
	}
	// Replaying a finished job's events from an offset gives the rest of the log.
	resp, raw := e.do("GET", fmt.Sprintf("/jobs/%d/log", int(id)), nil)
	if resp.StatusCode != 200 || !strings.Contains(raw["_raw"].(string), "line 2") {
		t.Fatalf("raw log: %v", raw)
	}

	// history search by parameter value and pagination
	_, list := e.do("GET", "/jobs?q=World%20Wide", nil)
	if list["total"] != float64(1) {
		t.Fatalf("search: %v", list)
	}
	_, list = e.do("GET", "/jobs?q=nothing-like-this", nil)
	if list["total"] != float64(0) {
		t.Fatalf("search miss: %v", list)
	}
	_, list = e.do("GET", "/jobs?status=failed,cancelled&tool=hello", nil)
	if list["total"] != float64(0) {
		t.Fatalf("status filter: %v", list)
	}

	// re-run keeps params and output folder
	resp, rerun := e.do("POST", fmt.Sprintf("/jobs/%d/rerun", int(id)), nil)
	if resp.StatusCode != 201 || rerun["trigger"] != "rerun" || rerun["parent_job_id"] != id ||
		rerun["out"].(map[string]any)["rel"] != "sub/out" {
		t.Fatalf("rerun: %d %v", resp.StatusCode, rerun)
	}
	e.waitJob(rerun["id"].(float64))
	// not resumable
	if resp, _ := e.do("POST", fmt.Sprintf("/jobs/%d/resume", int(id)), nil); resp.StatusCode != 409 {
		t.Fatalf("resume: %d", resp.StatusCode)
	}
}

func TestCancelViaAPI(t *testing.T) {
	e := newJobEnv(t)
	e.login()
	_, tool := e.do("POST", "/tools/import", map[string]string{"name": "Sleepy", "script": "#!/bin/sh\necho sleeping\nsleep 30\n"})
	resp, job := e.do("POST", "/jobs", map[string]any{"tool": tool["slug"], "params": map[string]any{}})
	if resp.StatusCode != 201 {
		t.Fatalf("%d %v", resp.StatusCode, job)
	}
	id := job["id"].(float64)
	for range 200 {
		_, j := e.do("GET", fmt.Sprintf("/jobs/%d", int(id)), nil)
		if j["status"] == "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if resp, _ := e.do("POST", fmt.Sprintf("/jobs/%d/cancel", int(id)), nil); resp.StatusCode != 200 {
		t.Fatalf("cancel: %d", resp.StatusCode)
	}
	if j := e.waitJob(id); j["status"] != "cancelled" {
		t.Fatalf("status %v", j["status"])
	}
	if resp, _ := e.do("POST", fmt.Sprintf("/jobs/%d/cancel", int(id)), nil); resp.StatusCode != 409 {
		t.Fatalf("cancel twice: %d", resp.StatusCode)
	}
}

func TestToolsAPI(t *testing.T) {
	e := newJobEnv(t)
	e.login()
	_, _ = e.do("POST", "/tools/import", map[string]string{"name": "A tool", "script": "#!/bin/sh\ntrue\n"})
	resp, _ := e.do("GET", "/tools", nil)
	if resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	resp, detail := e.do("GET", "/tools/a-tool", nil)
	if resp.StatusCode != 200 || !strings.Contains(detail["manifest_yaml"].(string), "slug: a-tool") || detail["script"] != "#!/bin/sh\ntrue\n" {
		t.Fatalf("detail: %v", detail)
	}
	_, v := e.do("POST", "/tools/validate", map[string]string{"yaml": "schema: 1\nslug: a-tool\n"})
	if v["valid"] != false || len(v["problems"].([]any)) == 0 {
		t.Fatalf("validate: %v", v)
	}
	y := strings.Replace(detail["manifest_yaml"].(string), "title: A tool", "title: Renamed", 1)
	resp, saved := e.do("PUT", "/tools/a-tool/manifest", map[string]string{"yaml": y})
	if resp.StatusCode != 200 || saved["title"] != "Renamed" {
		t.Fatalf("save: %d %v", resp.StatusCode, saved)
	}
	if resp, _ := e.do("PUT", "/tools/a-tool/manifest", map[string]string{"yaml": "schema: 1"}); resp.StatusCode != 400 {
		t.Fatalf("save invalid: %d", resp.StatusCode)
	}
	if resp, _ := e.do("DELETE", "/tools/a-tool", nil); resp.StatusCode != 204 {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	if resp, _ := e.do("GET", "/tools/a-tool", nil); resp.StatusCode != 404 {
		t.Fatalf("after delete: %d", resp.StatusCode)
	}
}
