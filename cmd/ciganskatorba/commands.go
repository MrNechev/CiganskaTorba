package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/auth"
	"github.com/MrNechev/CiganskaTorba/internal/config"
	"github.com/MrNechev/CiganskaTorba/internal/server"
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

	api := http.NewServeMux()
	api.HandleFunc("GET /version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"version": version, "commit": commit})
	})

	h, err := server.Handler(server.Options{Config: cfg, Logger: logger, API: api, Web: web.FS()})
	if err != nil {
		return err
	}
	return server.Run(ctx, cfg.Addr(), h, logger)
}

func validateTools(_ []string, stdout io.Writer) error {
	_, _ = fmt.Fprintln(stdout, "no tools to validate")
	return nil
}

func hashPassword(_ []string, stdin io.Reader, stdout io.Writer) error {
	_, _ = fmt.Fprint(os.Stderr, "Password: ")
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	pw := strings.TrimRight(line, "\r\n")
	if pw == "" {
		return errors.New("empty password")
	}
	h, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(stdout, h)
	_, _ = fmt.Fprintln(os.Stderr, "Put it in .env as CT_PASSWORD_HASH='<hash>' (single quotes: the hash contains $).")
	return nil
}

func healthcheck(args []string) error {
	url := "http://127.0.0.1:8080/healthz"
	if p := os.Getenv("CT_PORT"); p != "" {
		url = "http://127.0.0.1:" + p + "/healthz"
	}
	if len(args) > 0 {
		url = args[0]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz returned %s", resp.Status)
	}
	return nil
}
