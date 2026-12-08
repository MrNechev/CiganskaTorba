# Development

## Layout

```
cmd/ciganskatorba/   main: serve, validate-tools, hash-password, healthcheck
internal/
  config/            env parsing + validation
  server/            http server, static UI, middleware
  api/               JSON handlers, SSE
  auth/              login, sessions, api tokens, rate limit
  fsroots/           roots, path jail, browse
  tools/             manifest schema, loader, validator, registry, importer
  runner/            queue, lanes, exec, process groups, pty, log capture, markers, masking
  jobs/              job lifecycle, resume
  library/           scanner, identify, archive gen/ingest, adopt
  secrets/           encryption, storage, cookie parsing/expiry
  scheduler/         cron schedules
  store/             sqlite, goose migrations, sqlc queries
web/                 SvelteKit SPA (Svelte 5, TypeScript, Tailwind v4); built into web/build and embedded
tools/builtin/       built-in tools (tool.yaml + run.sh)
tools/test/          smoke tests with fake downloaders, Python tests (push-cookies, gallery-dl config)
contrib/push-cookies push browser cookies to the app
deploy/              compose + .env examples
```

## Running locally

```sh
make dev
```

starts Vite on `:5173` and the Go server on `:8080` (`CT_DEV_PROXY` makes the Go
server proxy UI requests to Vite, so there is one origin). Log in as
`admin` / `dev`. State goes to `./dev/`.

## Tests

```sh
make test   # go test -race, vitest, tool smoke tests
make lint
```

`make smoke` runs the built-in tools against fake `yt-dlp` / `gallery-dl`
binaries that record their arguments, and the Python tests in `tools/test`. The
gallery-dl config tests import the real gallery-dl; they run only when it is
installed (`pip install -r toolbox/requirements.txt`). CI always runs them with
the pinned version.

## Database

SQLite via `modernc.org/sqlite` (pure Go, `CGO_ENABLED=0`). Migrations live in
`internal/store/migrations` (goose, embedded, run on start). Queries are written
in `internal/store/queries/*.sql` and compiled with [sqlc](https://sqlc.dev):

```sh
make sqlc   # docker run sqlc/sqlc generate
```

The generated code in `internal/store/db` is committed.

## Releases

Conventional Commits on `main` feed release-please, which keeps a release PR
open. Merging it tags `vX.Y.Z`, writes `CHANGELOG.md` and builds the
multi-arch image with tags `X.Y.Z`, `X.Y`, `X` and `latest`. Every push to `main`
publishes `edge` and `sha-<short>`.

After the very first image push, the GHCR package has to be made **public**
once: GitHub → Packages → ciganskatorba → Package settings → Change visibility.
