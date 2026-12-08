package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/api"
	"github.com/MrNechev/CiganskaTorba/internal/auth"
	"github.com/MrNechev/CiganskaTorba/internal/config"
	"github.com/MrNechev/CiganskaTorba/internal/fsroots"
	"github.com/MrNechev/CiganskaTorba/internal/server"
	"github.com/MrNechev/CiganskaTorba/internal/store"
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

	a := api.New(api.Deps{
		Config: cfg, Logger: logger, Store: st, Auth: authSvc, Roots: roots,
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
