// Package notify posts a webhook when a job finishes.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/store/db"
)

// Setting keys in the settings table.
const (
	keyURL     = "webhook.url"
	keyEvents  = "webhook.events"
	keyFormat  = "webhook.format"
	keyBaseURL = "public_url"
)

// Event filters.
const (
	EventsAll      = "all"      // every finished job
	EventsFailures = "failures" // failed and stopped-resumable jobs
)

// Body formats.
const (
	FormatJSON = "json" // application/json payload (below)
	FormatText = "text" // text/plain message, e.g. for ntfy
)

// Settings configure the webhook.
type Settings struct {
	URL     string `json:"url"`      // "" = off
	Events  string `json:"events"`   // all | failures
	Format  string `json:"format"`   // json | text
	BaseURL string `json:"base_url"` // public address of the app, for links (optional)
}

// Payload is the JSON body.
type Payload struct {
	Event string    `json:"event"` // job.finished | test
	Text  string    `json:"text"`  // one-line summary
	URL   string    `json:"url,omitempty"`
	Job   jobs.View `json:"job"`
}

// Notifier watches job events and sends webhooks.
type Notifier struct {
	Store  *store.Store
	Jobs   *jobs.Service
	Hub    *runner.Hub
	Logger *slog.Logger
	Client *http.Client // optional

	mu   sync.Mutex
	sent map[int64]bool // jobs already notified (a status may be published twice)
}

// Load reads the settings.
func Load(ctx context.Context, st *store.Store) (Settings, error) {
	s := Settings{Events: EventsAll, Format: FormatJSON}
	get := func(k string, dst *string) error {
		v, err := st.GetSetting(ctx, k)
		if store.IsNotFound(err) {
			return nil
		}
		if err == nil && v != "" {
			*dst = v
		}
		return err
	}
	for k, dst := range map[string]*string{keyURL: &s.URL, keyEvents: &s.Events, keyFormat: &s.Format, keyBaseURL: &s.BaseURL} {
		if err := get(k, dst); err != nil {
			return s, err
		}
	}
	return s, nil
}

// Validate normalises and checks settings.
func (s *Settings) Validate() map[string]string {
	fields := map[string]string{}
	s.URL = strings.TrimSpace(s.URL)
	s.BaseURL = strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	if s.Events == "" {
		s.Events = EventsAll
	}
	if s.Format == "" {
		s.Format = FormatJSON
	}
	check := func(field, raw string) {
		if raw == "" {
			return
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			fields[field] = "must be an http:// or https:// URL"
		}
	}
	check("url", s.URL)
	check("base_url", s.BaseURL)
	if s.Events != EventsAll && s.Events != EventsFailures {
		fields["events"] = "must be all or failures"
	}
	if s.Format != FormatJSON && s.Format != FormatText {
		fields["format"] = "must be json or text"
	}
	return fields
}

// Save stores settings (call Validate first).
func Save(ctx context.Context, st *store.Store, s Settings) error {
	for k, v := range map[string]string{keyURL: s.URL, keyEvents: s.Events, keyFormat: s.Format, keyBaseURL: s.BaseURL} {
		if err := st.SetSetting(ctx, db.SetSettingParams{Key: k, Value: v}); err != nil {
			return err
		}
	}
	return nil
}

// Run sends webhooks for finished jobs until ctx ends.
func (n *Notifier) Run(ctx context.Context) {
	ch, unsub := n.Hub.SubscribeAll()
	defer unsub()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if ev.Type != "status" {
				continue
			}
			st, ok := ev.Data.(runner.JobStatus)
			if !ok || !runner.IsFinal(st.Status) || !n.first(ev.JobID) {
				continue
			}
			go n.jobFinished(context.WithoutCancel(ctx), ev.JobID)
		}
	}
}

func (n *Notifier) first(id int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.sent == nil || len(n.sent) > 1000 {
		n.sent = map[int64]bool{}
	}
	if n.sent[id] {
		return false
	}
	n.sent[id] = true
	return true
}

func wanted(events, status string) bool {
	if events == EventsFailures {
		return status == runner.StatusFailed || status == runner.StatusStoppedResumable
	}
	return status != runner.StatusQueued && status != runner.StatusRunning
}

func (n *Notifier) jobFinished(ctx context.Context, id int64) {
	s, err := Load(ctx, n.Store)
	if err != nil || s.URL == "" {
		return
	}
	v, err := n.Jobs.Get(ctx, id)
	if err != nil || !wanted(s.Events, v.Status) {
		return
	}
	if err := n.send(ctx, s, "job.finished", v); err != nil {
		n.Logger.Warn("webhook failed", "job", id, "err", err)
		return
	}
	n.Logger.Info("webhook sent", "job", id, "status", v.Status)
}

// Test sends a sample notification with the given settings.
func (n *Notifier) Test(ctx context.Context, s Settings) error {
	v := jobs.View{ID: 0, Tool: "test", ToolTitle: "CiganskaTorba", Status: runner.StatusSucceeded}
	if list, err := n.Jobs.List(ctx, jobs.ListFilter{Page: 1, PerPage: 1}); err == nil && len(list.Jobs) > 0 {
		v = list.Jobs[0]
	}
	return n.send(ctx, s, "test", v)
}

var statusIcon = map[string]string{
	runner.StatusSucceeded:        "✅",
	runner.StatusFailed:           "❌",
	runner.StatusCancelled:        "⏹",
	runner.StatusStoppedResumable: "⏸",
}

// Summary is the one-line text of a notification.
func Summary(v jobs.View) string {
	icon := statusIcon[v.Status]
	if icon == "" {
		icon = "•"
	}
	parts := []string{fmt.Sprintf("job #%d", v.ID)}
	if v.Files > 0 {
		parts = append(parts, fmt.Sprintf("%d file%s", v.Files, map[bool]string{true: "", false: "s"}[v.Files == 1]))
	}
	if v.DurationMS != nil {
		parts = append(parts, (time.Duration(*v.DurationMS) * time.Millisecond).Round(time.Second).String())
	}
	text := fmt.Sprintf("%s %s %s (%s)", icon, v.ToolTitle, v.Status, strings.Join(parts, ", "))
	if v.Error != "" && v.Status != runner.StatusSucceeded {
		text += ": " + v.Error
	}
	return text
}

func (n *Notifier) send(ctx context.Context, s Settings, event string, v jobs.View) error {
	if s.URL == "" {
		return errors.New("no webhook URL set")
	}
	p := Payload{Event: event, Text: Summary(v), Job: v}
	if event == "test" {
		p.Text = "Test from CiganskaTorba: " + p.Text
	}
	if s.BaseURL != "" && v.ID > 0 {
		p.URL = fmt.Sprintf("%s/jobs/%d", s.BaseURL, v.ID)
	}
	var body []byte
	ctype := "application/json"
	if s.Format == FormatText {
		ctype = "text/plain; charset=utf-8"
		body = []byte(p.Text)
		if p.URL != "" {
			body = append(body, "\n"+p.URL...)
		}
	} else {
		var err error
		if body, err = json.Marshal(p); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", ctype)
	req.Header.Set("User-Agent", "CiganskaTorba-webhook")
	client := n.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("the webhook answered %s", resp.Status)
	}
	return nil
}
