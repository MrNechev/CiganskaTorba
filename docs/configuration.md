# Configuration

All configuration is done with environment variables (usually in `.env`, loaded
by `env_file:` in compose). Invalid values stop the app at start-up with a
message listing every problem.

## Variables

| Variable | Default | Description |
|---|---|---|
| `CT_USERNAME` | `admin` | Login name. |
| `CT_PASSWORD` | – | Login password. **One of `CT_PASSWORD` / `CT_PASSWORD_HASH` is required.** |
| `CT_PASSWORD_HASH` | – | argon2id (`$argon2id$…`) or bcrypt (`$2b$…`) hash; wins over `CT_PASSWORD`. Create one with `ciganskatorba hash-password`. Quote it with single quotes in `.env`. |
| `PUID` / `PGID` | `1000` | Used by the compose file's `user:`; files are created as this user. |
| `TZ` | – | Time zone for logs and [schedules](schedules-and-notifications.md), e.g. `Europe/Sofia`. Default UTC. |
| `CT_PORT` | `8080` | HTTP port inside the container. |
| `CT_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `CT_MAX_CONCURRENT_JOBS` | `3` | Maximum jobs running at once, across all lanes. |
| `CT_SCAN_INTERVAL` | `6h` | Periodic library rescan. `0` disables it. Units: `s`, `m`, `h`, `d`. |
| `CT_SESSION_TTL` | `720h` | Session lifetime; extended while you use the app. |
| `CT_SECRET_KEY` | – | Key that encrypts stored secrets. If empty, a random key is generated into `/config/secret.key` (mode 0600). If you change it later, re-enter your secrets. |
| `CT_COOKIE_SECURE` | `auto` | `Secure` flag of the session cookie: `auto` (when the request came over HTTPS or with `X-Forwarded-Proto: https`), `true`, `false`. |
| `CT_TRUSTED_ORIGINS` | – | Comma-separated extra origins allowed to make state-changing requests, for reverse proxies that rewrite `Host` (e.g. `https://box.tailnet.ts.net`). |

### Paths (normally left alone)

| Variable | Default (image) | Description |
|---|---|---|
| `CT_CONFIG_DIR` | `/config` | App state. |
| `CT_DATA_DIR` | `/data` | Every sub-directory is a root. |
| `CT_BUILTIN_TOOLS_DIR` | `/app/tools/builtin` | Built-in tools shipped in the image. |
| `CT_WORK_DIR` | `$TMPDIR/ciganskatorba` | Per-job temp directories (deleted when the job ends). |
| `CT_LISTEN_HOST` | (all) | Interface to bind inside the container. |

## What lives in `/config`

| Path | Content |
|---|---|
| `ciganskatorba.db` | SQLite database (WAL mode: also `-wal`/`-shm` files) |
| `secret.key` | Generated secret key (if `CT_SECRET_KEY` is empty) |
| `tools/<slug>/` | Imported and hand-written tools |
| `logs/<job>.log` | Raw job logs |
| `home/` | `$HOME` of tool processes (yt-dlp/gallery-dl caches and config) |
| `toolbox-overlay/` | Downloaders upgraded in-app |

## Toolbox overlay

yt-dlp and gallery-dl are pinned in the image (`toolbox/requirements.txt`), and
every new upstream release arrives as a patch release of CiganskaTorba. Sites
break faster than that, so **Settings → Toolbox → Update downloaders** installs
the latest releases right away:

- It runs the built-in **Update downloaders** tool (`toolbox-update`) as a
  normal job, so you can watch its log, and it appears in the history.
- The tool runs `pip install --upgrade --target` into
  `/config/toolbox-overlay.new`. Only when that succeeds does the new folder
  replace `/config/toolbox-overlay`, so a failed update changes nothing.
- When `/config/toolbox-overlay` exists, it comes first on `PYTHONPATH` and
  `PATH` for every tool, so its versions win over the image's.
- Settings shows the image version, the overlay version and the version in use
  for each package, plus the versions of ffmpeg, deno, exiftool, ImageMagick
  and Python.
- **Reset to image versions** deletes the overlay.
- Tick **include pre-releases** to get yt-dlp's nightly builds (`pip --pre`).
- Schedule the **Update downloaders** tool (e.g. `0 4 * * 1`) to stay current
  automatically.

The overlay survives restarts and image upgrades. At startup it is removed
automatically when it has nothing newer than the image, i.e. when every
package in it has the same or an older version (logged as `toolbox overlay
removed`). If only some packages are older, which can happen after a partial
update, Settings marks them **older**: update again or reset.

