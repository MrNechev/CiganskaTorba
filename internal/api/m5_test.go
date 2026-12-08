package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const echoManifest = `schema: 1
slug: %s
title: %s
entrypoint: run.sh
params:
  - name: secs
    type: string
  - name: fail
    type: bool
output:
  required: false
`

const echoScript = `#!/usr/bin/env bash
sleep "${CT_PARAM_SECS:-0}"
echo "hello from $CT_TOOL"
if [ -n "${CT_PARAM_FAIL:-}" ]; then echo "boom" >&2; exit 1; fi
`

func (e *testEnv) installEcho(slug, title string) {
	e.t.Helper()
	e.installTool(slug, fmt.Sprintf(echoManifest, slug, title), echoScript)
}

func TestToolSettingsAndFork(t *testing.T) {
	e := newJobEnv(t)
	e.login()
	e.installEcho("echo", "Echo")

	resp, body := e.do("PUT", "/tools/echo/settings", map[string]any{
		"default_out": map[string]string{"root": "media", "rel": "/sub/"}, "dedup_scope": "", "pinned": true,
	})
	if resp.StatusCode != 200 || body["pinned"] != true || body["default_out"].(map[string]any)["rel"] != "sub" {
		t.Fatalf("put settings: %d %v", resp.StatusCode, body)
	}
	_, tool := e.do("GET", "/tools/echo", nil)
	if s := tool["tool"].(map[string]any)["settings"].(map[string]any); s["pinned"] != true {
		t.Errorf("tool settings: %v", s)
	}
	list := e.list("/tools")
	if len(list) != 1 || list[0]["settings"].(map[string]any)["pinned"] != true {
		t.Errorf("list settings: %v", list)
	}
	for name, req := range map[string]map[string]any{
		"bad scope": {"dedup_scope": "everywhere"},
		"escape":    {"default_out": map[string]string{"root": "media", "rel": "../x"}},
		"no root":   {"default_out": map[string]string{"root": "nope", "rel": ""}},
	} {
		if resp, body := e.do("PUT", "/tools/echo/settings", req); resp.StatusCode != 400 {
			t.Errorf("%s: %d %v", name, resp.StatusCode, body)
		}
	}
	if resp, _ := e.do("PUT", "/tools/nope/settings", map[string]any{}); resp.StatusCode != 404 {
		t.Errorf("unknown tool: %d", resp.StatusCode)
	}

	resp, fork := e.do("POST", "/tools/echo/fork", map[string]any{"title": "Echo two"})
	if resp.StatusCode != 201 || fork["slug"] != "echo-two" || fork["valid"] != true || fork["title"] != "Echo two" || fork["builtin"] != false {
		t.Fatalf("fork: %d %v", resp.StatusCode, fork)
	}
	if resp, _ := e.do("POST", "/tools/nope/fork", map[string]any{}); resp.StatusCode != 404 {
		t.Errorf("fork unknown: %d", resp.StatusCode)
	}
	if resp, _ := e.do("POST", "/tools/echo/fork", map[string]any{"slug": "echo-two"}); resp.StatusCode != 400 {
		t.Errorf("fork onto a taken slug: %d", resp.StatusCode)
	}

	// Deleting a tool drops its settings.
	if resp, _ := e.do("DELETE", "/tools/echo", nil); resp.StatusCode != 204 {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	e.installEcho("echo", "Echo")
	_, tool = e.do("GET", "/tools/echo", nil)
	if s := tool["tool"].(map[string]any)["settings"].(map[string]any); s["pinned"] != false {
		t.Errorf("settings survived delete: %v", s)
	}
}

func TestSchedulesAPI(t *testing.T) {
	e := newJobEnv(t)
	e.login()
	e.installEcho("echo", "Echo")

	for name, in := range map[string]map[string]any{
		"bad cron":   {"tool": "echo", "cron": "every day"},
		"too often":  {"tool": "echo", "cron": "@every 10s"},
		"tz":         {"tool": "echo", "cron": "TZ=UTC 0 3 * * *"},
		"no tool":    {"tool": "nope", "cron": "@daily"},
		"bad params": {"tool": "echo", "cron": "@daily", "params": map[string]any{"nope": 1}},
		"bad out":    {"tool": "echo", "cron": "@daily", "out": map[string]string{"root": "media", "rel": "../escape"}},
	} {
		resp, body := e.do("POST", "/schedules", in)
		if resp.StatusCode != 400 || body["fields"] == nil {
			t.Errorf("%s: %d %v", name, resp.StatusCode, body)
		}
	}

	resp, sc := e.do("POST", "/schedules", map[string]any{
		"name": "nightly", "tool": "echo", "cron": "0 3 * * *", "params": map[string]any{"secs": "1"},
		"out": map[string]string{"root": "media", "rel": "sub"},
	})
	if resp.StatusCode != 201 || sc["enabled"] != true || sc["next_run_at"] == nil || sc["tool_title"] != "Echo" {
		t.Fatalf("create: %d %v", resp.StatusCode, sc)
	}
	next, _ := time.Parse(time.RFC3339, sc["next_run_at"].(string))
	if h := next.In(time.Local).Hour(); h != 3 || time.Until(next) > 24*time.Hour {
		t.Errorf("next run %v", next)
	}
	id := int(sc["id"].(float64))
	if l := e.list("/schedules"); len(l) != 1 {
		t.Errorf("list: %v", l)
	}

	// Run now; a second run while the first is going is refused.
	resp, job := e.do("POST", fmt.Sprintf("/schedules/%d/run", id), nil)
	if resp.StatusCode != 201 || job["trigger"] != "schedule" || job["schedule_id"] != float64(id) {
		t.Fatalf("run now: %d %v", resp.StatusCode, job)
	}
	if resp, body := e.do("POST", fmt.Sprintf("/schedules/%d/run", id), nil); resp.StatusCode != 409 || !strings.Contains(body["error"].(string), "still") {
		t.Errorf("overlapping run: %d %v", resp.StatusCode, body)
	}
	j := e.waitJob(job["id"].(float64))
	if j["status"] != "succeeded" || j["out"].(map[string]any)["rel"] != "sub" {
		t.Errorf("job: %v", j)
	}
	_, sc = e.do("GET", fmt.Sprintf("/schedules/%d", id), nil)
	if sc["last_run_status"] != "succeeded" || sc["last_run_job_id"] != job["id"] || sc["last_error"] != "" {
		t.Errorf("after run: %v", sc)
	}
	// History can be filtered to the schedule's jobs via schedule_id in the list.
	_, hist := e.do("GET", "/jobs?tool=echo", nil)
	if js := hist["jobs"].([]any); len(js) != 1 || js[0].(map[string]any)["schedule_id"] != float64(id) {
		t.Errorf("history: %v", hist)
	}

	// Pause, edit, delete.
	resp, sc = e.do("PUT", fmt.Sprintf("/schedules/%d/enabled", id), map[string]bool{"enabled": false})
	if resp.StatusCode != 200 || sc["enabled"] != false || sc["next_run_at"] != nil {
		t.Errorf("pause: %d %v", resp.StatusCode, sc)
	}
	resp, sc = e.do("PUT", fmt.Sprintf("/schedules/%d", id), map[string]any{
		"name": "hourly", "cron": "@hourly", "params": map[string]any{"secs": "0"}, "enabled": true,
	})
	if resp.StatusCode != 200 || sc["cron"] != "@hourly" || sc["name"] != "hourly" || sc["enabled"] != true || sc["out"] != nil {
		t.Errorf("update: %d %v", resp.StatusCode, sc)
	}
	if resp, _ := e.do("PUT", fmt.Sprintf("/schedules/%d", id), map[string]any{"cron": "nope"}); resp.StatusCode != 400 {
		t.Errorf("update with bad cron: %d", resp.StatusCode)
	}
	if resp, _ := e.do("DELETE", fmt.Sprintf("/schedules/%d", id), nil); resp.StatusCode != 204 {
		t.Errorf("delete: %d", resp.StatusCode)
	}
	if resp, _ := e.do("GET", fmt.Sprintf("/schedules/%d", id), nil); resp.StatusCode != 404 {
		t.Errorf("deleted: %d", resp.StatusCode)
	}
	if resp, _ := e.do("POST", fmt.Sprintf("/schedules/%d/run", id), nil); resp.StatusCode != 404 {
		t.Errorf("run deleted: %d", resp.StatusCode)
	}
	// The job stays in the history.
	if resp, j := e.do("GET", fmt.Sprintf("/jobs/%d", int(job["id"].(float64))), nil); resp.StatusCode != 200 || j["schedule_id"] != nil {
		t.Errorf("job after schedule delete: %d %v", resp.StatusCode, j)
	}
}

type hook struct {
	ctype string
	body  string
}

func TestWebhook(t *testing.T) {
	got := make(chan hook, 10)
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- hook{r.Header.Get("Content-Type"), string(b)}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	wait := func() hook {
		t.Helper()
		select {
		case h := <-got:
			return h
		case <-time.After(5 * time.Second):
			t.Fatal("no webhook received")
		}
		return hook{}
	}

	e := newJobEnv(t)
	e.login()
	e.installEcho("echo", "Echo")

	if resp, body := e.do("PUT", "/settings/webhook", map[string]any{"url": "ftp://x"}); resp.StatusCode != 400 {
		t.Errorf("bad url: %d %v", resp.StatusCode, body)
	}
	resp, s := e.do("PUT", "/settings/webhook", map[string]any{"url": srv.URL, "base_url": "https://torba.example/"})
	if resp.StatusCode != 200 || s["events"] != "all" || s["format"] != "json" || s["base_url"] != "https://torba.example" {
		t.Fatalf("save: %d %v", resp.StatusCode, s)
	}
	_, job := e.do("POST", "/jobs", map[string]any{"tool": "echo", "params": map[string]any{}})
	e.waitJob(job["id"].(float64))
	h := wait()
	var p struct {
		Event string         `json:"event"`
		Text  string         `json:"text"`
		URL   string         `json:"url"`
		Job   map[string]any `json:"job"`
	}
	if err := json.Unmarshal([]byte(h.body), &p); err != nil || h.ctype != "application/json" {
		t.Fatalf("payload %q: %v", h.body, err)
	}
	if p.Event != "job.finished" || p.Job["status"] != "succeeded" || p.Job["id"] != job["id"] ||
		!strings.Contains(p.Text, "Echo succeeded") || p.URL != fmt.Sprintf("https://torba.example/jobs/%d", int(job["id"].(float64))) {
		t.Errorf("payload: %+v", p)
	}

	// Failures only, as plain text.
	if resp, _ := e.do("PUT", "/settings/webhook", map[string]any{"url": srv.URL, "events": "failures", "format": "text"}); resp.StatusCode != 200 {
		t.Fatal("save failures")
	}
	_, ok := e.do("POST", "/jobs", map[string]any{"tool": "echo", "params": map[string]any{}})
	e.waitJob(ok["id"].(float64))
	_, bad := e.do("POST", "/jobs", map[string]any{"tool": "echo", "params": map[string]any{"fail": true}})
	e.waitJob(bad["id"].(float64))
	h = wait()
	if !strings.HasPrefix(h.ctype, "text/plain") || !strings.Contains(h.body, "Echo failed") || !strings.Contains(h.body, fmt.Sprintf("job #%d", int(bad["id"].(float64)))) {
		t.Errorf("failure hook: %+v", h)
	}
	select {
	case extra := <-got:
		t.Errorf("unexpected webhook: %+v", extra)
	case <-time.After(300 * time.Millisecond):
	}

	// The test button uses the posted settings; a failing endpoint is reported.
	if resp, body := e.do("POST", "/settings/webhook/test", map[string]any{"url": srv.URL}); resp.StatusCode != 200 {
		t.Errorf("test: %d %v", resp.StatusCode, body)
	}
	if h := wait(); !strings.Contains(h.body, `"event":"test"`) {
		t.Errorf("test payload: %s", h.body)
	}
	status = http.StatusInternalServerError
	if resp, body := e.do("POST", "/settings/webhook/test", map[string]any{"url": srv.URL}); resp.StatusCode != 502 || !strings.Contains(body["error"].(string), "500") {
		t.Errorf("failing endpoint: %d %v", resp.StatusCode, body)
	}
	<-got
	// Turning it off.
	if resp, s := e.do("PUT", "/settings/webhook", map[string]any{"url": ""}); resp.StatusCode != 200 || s["url"] != "" {
		t.Errorf("off: %d %v", resp.StatusCode, s)
	}
}

func TestToolboxAPI(t *testing.T) {
	e := newJobEnv(t)
	e.login()
	overlay := filepath.Join(e.cfg.ConfigDir, "toolbox-overlay")

	resp, tb := e.do("GET", "/toolbox", nil)
	if resp.StatusCode != 200 || tb["overlay"] != false || len(tb["packages"].([]any)) != 2 || tb["last_update"] != nil {
		t.Fatalf("toolbox: %d %v", resp.StatusCode, tb)
	}
	// Without the update tool, updating is a 404.
	if resp, _ := e.do("POST", "/toolbox/update", map[string]any{}); resp.StatusCode != 404 {
		t.Errorf("update without tool: %d", resp.StatusCode)
	}

	// A fake update tool that writes an overlay like pip --target would.
	e.installTool("toolbox-update", `schema: 1
slug: toolbox-update
title: Update downloaders
entrypoint: run.sh
params:
  - name: pre
    type: bool
`, `#!/usr/bin/env bash
sleep 0.5
mkdir -p "`+overlay+`/yt_dlp-2099.1.1.dist-info"
printf 'Metadata-Version: 2.1\nName: yt-dlp\nVersion: 2099.1.1\n\nlong description\n' > "`+overlay+`/yt_dlp-2099.1.1.dist-info/METADATA"
echo "pre=${CT_PARAM_PRE:-}"
`)
	resp, job := e.do("POST", "/toolbox/update", map[string]any{"pre": true})
	if resp.StatusCode != 201 || job["tool"] != "toolbox-update" || job["params"].(map[string]any)["pre"] != true {
		t.Fatalf("update: %d %v", resp.StatusCode, job)
	}
	if resp, _ := e.do("POST", "/toolbox/update", map[string]any{}); resp.StatusCode != 409 {
		t.Errorf("second update: %d", resp.StatusCode)
	}
	if resp, _ := e.do("DELETE", "/toolbox/overlay", nil); resp.StatusCode != 409 {
		t.Errorf("reset while updating: %d", resp.StatusCode)
	}
	e.waitJob(job["id"].(float64))
	_, tb = e.do("GET", "/toolbox", nil)
	pkgs := tb["packages"].([]any)
	yt := pkgs[0].(map[string]any)
	if tb["overlay"] != true || tb["updating"] != false || yt["name"] != "yt-dlp" || yt["overlay"] != "2099.1.1" || yt["active"] != "2099.1.1" ||
		tb["last_update"].(map[string]any)["status"] != "succeeded" {
		t.Errorf("after update: %v", tb)
	}

	resp, tb = e.do("DELETE", "/toolbox/overlay", nil)
	if resp.StatusCode != 200 || tb["overlay"] != false {
		t.Errorf("reset: %d %v", resp.StatusCode, tb)
	}
	if _, err := os.Stat(overlay); !os.IsNotExist(err) {
		t.Errorf("overlay still there: %v", err)
	}
}
