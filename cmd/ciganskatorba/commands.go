package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/MrNechev/CiganskaTorba/internal/auth"
	"github.com/MrNechev/CiganskaTorba/internal/tools"
)

func validateTools(args []string, stdout io.Writer) error {
	dirs := args
	if len(dirs) == 0 {
		d := os.Getenv("CT_BUILTIN_TOOLS_DIR")
		if d == "" {
			d = "/app/tools/builtin"
		}
		dirs = []string{d}
	}
	bad := 0
	for _, dir := range dirs {
		list, err := tools.ValidateDir(dir)
		if err != nil {
			return err
		}
		for _, t := range list {
			if t.Valid() {
				_, _ = fmt.Fprintf(stdout, "ok      %s (%s)\n", t.Slug, t.Hash)
				continue
			}
			bad++
			_, _ = fmt.Fprintf(stdout, "INVALID %s: %s\n", t.Slug, t.Error)
		}
	}
	if bad > 0 {
		return fmt.Errorf("%d invalid tool(s)", bad)
	}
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
