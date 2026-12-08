package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/api"
	"github.com/MrNechev/CiganskaTorba/internal/auth"
	"github.com/MrNechev/CiganskaTorba/internal/config"
	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/jobs"
	"github.com/MrNechev/CiganskaTorba/internal/library"
	"github.com/MrNechev/CiganskaTorba/internal/notify"
	"github.com/MrNechev/CiganskaTorba/internal/runner"
	"github.com/MrNechev/CiganskaTorba/internal/scheduler"
	"github.com/MrNechev/CiganskaTorba/internal/secrets"
	"github.com/MrNechev/CiganskaTorba/internal/server"
	"github.com/MrNechev/CiganskaTorba/internal/store"
	"github.com/MrNechev/CiganskaTorba/internal/toolbox"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
	"github.com/MrNechev/CiganskaTorba/web"
)

func serve(ctx context.Context, stderr io.Writer) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)
	logger.Info("starting ciganskatorba", "version", version, "commit", commit)

	for _, d := range []string{cfg.ConfigDir, cfg.UserToolsDir(), cfg.LogsDir(), cfg.HomeDir(), cfg.WorkDir} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			if errors.Is(err, fs.ErrPermission) {
				return fmt.Errorf("create %s: %w\n"+
					"The app runs as uid %d, gid %d and cannot write there. Make the folder mounted at %s "+
					"writable by that user on the host, e.g. sudo chown -R %d:%d ./config",
					d, err, os.Getuid(), os.Getgid(), cfg.ConfigDir, os.Getuid(), os.Getgid())
			}
			return fmt.Errorf("create %s: %w", d, err)
		}
	}

	st, err := store.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	roots, err := fsroots.New(cfg.DataDir)
	if err != nil {
		return err
	}
	for _, r := range roots.List() {
		logger.Info("root", "name", r.Name, "path", r.Path, "writable", r.Writable)
	}
	if len(roots.List()) == 0 {
		logger.Warn("no roots found: mount directories under " + cfg.DataDir)
	}

	authSvc := auth.New(cfg, st, logger)
	go every(ctx, time.Hour, func() {
		if err := authSvc.Cleanup(ctx); err != nil {
			logger.Warn("session cleanup", "err", err)
		}
	})

	registry, err := tools.NewRegistry(cfg.BuiltinToolsDir, cfg.UserToolsDir())
	if err != nil {
		logger.Warn("loading tools", "err", err)
	}
	for _, t := range registry.List() {
		if !t.Valid() {
			logger.Warn("invalid tool", "slug", t.Slug, "err", t.Error)
		}
	}
	key, err := secrets.LoadKey(cfg.SecretKey, cfg.SecretKeyPath())
	if err != nil {
		return fmt.Errorf("secret key: %w", err)
	}
	secretSvc, err := secrets.New(st, key)
	if err != nil {
		return err
	}

	lib := library.New(st, roots, registry, logger)
	go lib.Run(ctx, cfg.ScanInterval)

	tb := &toolbox.Toolbox{Dir: cfg.ToolboxOverlayDir()}
	if removed, err := tb.PruneOutdated(ctx); err != nil {
		logger.Warn("toolbox overlay", "err", err)
	} else if removed {
		logger.Info("toolbox overlay removed: the image has the same or newer versions", "dir", tb.Dir)
	} else if tb.Active() {
		logger.Info("toolbox overlay in use", "dir", tb.Dir)
	}

	hub := runner.NewHub()
	run := runner.New(runner.Options{
		Store: st, Tools: registry, Roots: roots, Hub: hub, Logger: logger,
		LogsDir: cfg.LogsDir(), WorkRoot: cfg.WorkDir, MaxConcurrent: cfg.MaxConcurrentJobs,
		BaseEnv: func() []string { return toolEnv(cfg, tb) },
		Hooks:   []runner.Hook{&secrets.Hook{Secrets: secretSvc, Logger: logger}, &library.Hook{Library: lib}},
	})
	jobSvc := &jobs.Service{Store: st, Tools: registry, Roots: roots, Runner: run, Hub: hub, Secrets: secretSvc}
	sched := scheduler.New(st, jobSvc, registry, logger)
	go func() {
		if err := sched.Run(ctx); err != nil {
			logger.Error("scheduler stopped", "err", err)
		}
	}()
	notifier := &notify.Notifier{Store: st, Jobs: jobSvc, Hub: hub, Logger: logger}
	go notifier.Run(ctx)
	runnerDone := make(chan struct{})
	go func() { run.Start(ctx); close(runnerDone) }()
	defer func() { <-runnerDone }()

	a := api.New(api.Deps{
		Config: cfg, Logger: logger, Store: st, Auth: authSvc, Roots: roots,
		Tools: registry, Jobs: jobSvc, Runner: run, Hub: hub, Secrets: secretSvc, Library: lib,
		Scheduler: sched, Toolbox: tb, Notifier: notifier,
		Version: version, Commit: commit,
	})

	h, err := server.Handler(server.Options{
		Config: cfg, Logger: logger, API: a, Web: web.FS(),
		Health: func(ctx context.Context) error { return st.DB.PingContext(ctx) },
	})
	if err != nil {
		return err
	}
	return server.Run(ctx, cfg.Addr(), h, logger)
}

// every runs fn immediately and then at each interval until ctx is done.
func every(ctx context.Context, d time.Duration, fn func()) {
	fn()
	t := time.NewTicker(d)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn()
		}
	}
}

// toolEnv is the base environment of tool processes: the container
// environment without CT_* variables, with HOME pointing into /config.
func toolEnv(cfg *config.Config, tb *toolbox.Toolbox) []string {
	env := runner.DefaultBaseEnv()
	out := env[:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "HOME=") {
			out = append(out, kv)
		}
	}
	out = append(out, "HOME="+cfg.HomeDir(), "LANG=C.UTF-8", "CT_TOOLBOX_OVERLAY="+tb.Dir)
	// Downloaders upgraded in-app come first (later entries win in the runner).
	return append(out, tb.Env(out)...)
}
