package library

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

// Hook connects jobs to the library: before a job its output folder is
// linked and scanned and the downloader archives are generated from the
// index (dedup); afterwards new archive entries are read back and the folder
// is scanned again, so the job's files are indexed right away.
type Hook struct {
	Library *Service

	mu       sync.Mutex
	archives map[int64]*Archives
}

var _ runner.Hook = (*Hook)(nil)

type jobOptions struct {
	RedownloadMissing bool     `json:"redownload_missing"`
	Force             []string `json:"force"`
}

// Prepare implements runner.Hook.
func (h *Hook) Prepare(ctx context.Context, e *runner.Exec) error {
	m := e.Tool.Manifest
	lib := m.LibraryRules()
	j := e.Job
	if lib == nil || j.OutRoot == "" {
		return nil
	}
	s := h.Library
	if _, err := s.Link(ctx, j.OutRoot, j.OutBaseRel, e.Tool.Slug, true, true); err != nil {
		e.Log("library: could not link the output folder: %v", err)
		return nil
	}
	res, err := s.ScanPath(ctx, j.OutRoot, j.OutRel, nil)
	if err != nil {
		e.Log("library: scan failed: %v", err)
	}
	if j.DedupScope == "" || j.DedupScope == tools.ScopeOff || m.Dedup == nil || len(m.Dedup.Archives) == 0 {
		return nil
	}
	var opts jobOptions
	_ = json.Unmarshal([]byte(j.OptionsJson), &opts)
	sc := Scope{
		Kind: j.DedupScope, Platform: lib.Platform(), Tool: e.Tool.Slug, Root: j.OutRoot, Rel: j.OutRel,
		ExcludeMissing: opts.RedownloadMissing,
	}
	a, err := s.GenerateArchives(ctx, lib, m.Dedup.Archives, sc, opts.Force, e.WorkDir)
	if err != nil {
		return err
	}
	if a.GalleryDL != "" {
		e.Env = append(e.Env, "CT_ARCHIVE_GDL="+a.GalleryDL)
	}
	if a.YtDLP != "" {
		e.Env = append(e.Env, "CT_ARCHIVE_YTDLP="+a.YtDLP)
	}
	note := ""
	if opts.RedownloadMissing {
		note = ", deleted files will be downloaded again"
	}
	if len(opts.Force) > 0 {
		note += ", forced: " + joinMax(opts.Force, 5)
	}
	e.Log("dedup (%s): skipping %d known %s item(s)%s; %d file(s) in the output folder", j.DedupScope, a.Items, lib.Platform(), note, res.Files)
	h.mu.Lock()
	if h.archives == nil {
		h.archives = map[int64]*Archives{}
	}
	h.archives[j.ID] = a
	h.mu.Unlock()
	return nil
}

// Finish implements runner.Hook.
func (h *Hook) Finish(ctx context.Context, e *runner.Exec, _ runner.Result) {
	h.mu.Lock()
	a := h.archives[e.Job.ID]
	delete(h.archives, e.Job.ID)
	h.mu.Unlock()
	lib := e.Tool.Manifest.LibraryRules()
	j := e.Job
	if lib == nil || j.OutRoot == "" {
		return
	}
	// The runner's context may already be cancelled (cancel/shutdown); the
	// bookkeeping below is quick and should still happen.
	ctx = context.WithoutCancel(ctx)
	dry, _ := e.Values["dry_run"].(bool)
	if a != nil && !dry {
		if n, err := h.Library.IngestArchives(ctx, a, lib, j.OutRoot, j.OutRel, j.ID); err != nil {
			e.Log("library: reading the archive back failed: %v", err)
		} else if n > 0 {
			e.Log("library: recorded %d new archive entries", n)
		}
	}
	id := j.ID
	if res, err := h.Library.ScanPath(ctx, j.OutRoot, j.OutRel, &id); err != nil {
		e.Log("library: scan failed: %v", err)
	} else if res.New > 0 {
		e.Log("library: indexed %d new file(s)", res.New)
	}
}

func joinMax(list []string, n int) string {
	if len(list) <= n {
		return strings.Join(list, ", ")
	}
	return strings.Join(list[:n], ", ") + ", …"
}
