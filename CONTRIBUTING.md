# Contributing

Thanks for helping! Bug reports, docs fixes and new built-in tools are all welcome.

## Development setup

Requirements: Go (version in `go.mod`), Node.js 26+, and optionally Docker,
`shellcheck` and `golangci-lint` v2.

```sh
make dev        # Go server with hot reload on :8080, proxying the UI to Vite on :5173
make test       # go test -race + vitest
make lint       # gofmt, golangci-lint, svelte-check, prettier, shellcheck
make build      # web build + Go binary in ./bin
make docker     # local image ciganskatorba:dev
```

`make dev` creates `./dev/config` and `./dev/data/sample` and runs the server with
`CT_PASSWORD=dev`. Log in as `admin` / `dev`. Hot reload uses
[`air`](https://github.com/air-verse/air) when it is installed and falls back
to a plain `go run` otherwise.

## Commits and pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org/):
  `feat:`, `fix:`, `docs:`, `chore:`, `refactor:`, `test:`, `ci:`.
  The changelog and version numbers are generated from them by release-please.
- Keep docs in `docs/` in sync with behaviour changes in the same PR.
- CI must be green: gofmt, golangci-lint, `go test -race`, svelte-check, vitest,
  shellcheck, hadolint and a Docker build.

## Adding a built-in tool

See [docs/writing-tools.md](docs/writing-tools.md). Built-in tools live in
`tools/builtin/<slug>/` and need a shellcheck-clean script and a smoke test in
`tools/test/smoke.sh` that uses a fake downloader on `PATH`.
