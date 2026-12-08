// Command ciganskatorba is a self-hosted web app that wraps download scripts,
// writes their output straight into server storage and remembers what has
// already been downloaded.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

// Set at build time with -ldflags "-X main.version=... -X main.commit=...".
var (
	version = "dev"
	commit  = ""
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd {
	case "serve":
		err = serve(ctx, stderr)
	case "validate-tools":
		err = validateTools(args, stdout)
	case "hash-password":
		err = hashPassword(args, os.Stdin, stdout)
	case "healthcheck":
		err = healthcheck(args)
	case "version", "--version", "-v":
		_, _ = fmt.Fprintf(stdout, "ciganskatorba %s %s\n", version, commit)
	case "help", "--help", "-h":
		usage(stdout)
	default:
		usage(stderr)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "ciganskatorba:", err)
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage: ciganskatorba [command]

Commands:
  serve                      run the web server (default)
  validate-tools [dir...]    validate tool manifests (default: built-in tools dir)
  hash-password              read a password from stdin and print an argon2id hash for CT_PASSWORD_HASH
  healthcheck [url]          exit 0 if /healthz answers (used by the Docker HEALTHCHECK)
  version                    print the version
`)
}
