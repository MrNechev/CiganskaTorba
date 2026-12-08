# Security

## Threat model

CiganskaTorba exists to run scripts on your server from a browser: anyone who
can log in can execute arbitrary code **as the container user**, with access
to everything mounted into the container. Treat the login like an SSH key.

**Never expose it to the public internet.** It is meant for a LAN or a
Tailscale tailnet (decision D4). There is no multi-user model, no roles and no
OIDC, by design.

## What limits the blast radius

- The container runs as a **non-root** user (`user:` in compose), with **no
  Docker socket** and no extra capabilities. Scripts can only reach what is
  mounted: `/config` and the roots under `/data`. Mount roots read-only (`:ro`)
  when the app only needs to read them.
- **Path jail:** the API never accepts absolute paths. Every path is a
  `{root, rel}` pair; the server joins, cleans and resolves symlinks and rejects
  anything that ends up outside the root.
- User-supplied "arguments" are split shell-style into argv and **never passed
  through a shell**.

## Authentication

- One user, configured in `.env` (`CT_USERNAME`, `CT_PASSWORD` or
  `CT_PASSWORD_HASH`). Plain passwords are compared in constant time; hashes are
  argon2id or bcrypt. There are no default credentials.
- Failed logins are rate-limited per client IP with exponential back-off.
- Sessions are random 256-bit tokens stored (hashed) server-side in SQLite. The
  cookie is `HttpOnly`, `SameSite=Strict` and `Secure` per `CT_COOKIE_SECURE`
  (`auto` = when the request arrived over HTTPS).
- **CSRF:** every state-changing request must carry a same-origin `Origin` or
  `Sec-Fetch-Site` header (Go's `http.CrossOriginProtection`), on top of
  `SameSite=Strict`. Extra origins (reverse proxies) go in `CT_TRUSTED_ORIGINS`.
- **API tokens** (Settings page) are shown once and stored as SHA-256 hashes.
  They are only accepted by the endpoints meant for automation: creating or
  replacing a secret (`PUT /api/v1/secrets/{name}`, used by `push-cookies`).
  A token cannot read secrets, run tools or create other tokens.

## Secrets

Secrets (cookie files, API keys) are encrypted at rest with AES-256-GCM. The key
comes from `CT_SECRET_KEY` or is generated into `/config/secret.key` (mode
0600). The API never returns a secret's value. Scripts receive file secrets as
0600 files in the per-job temp dir (deleted when the job ends) and value
secrets as environment variables. Secret values that appear in job output are
replaced with `****` before the log is stored or streamed.

## Outbound connections

Apart from what your tools download, the app itself connects out only when you
ask it to:

- **Update downloaders** runs `pip` against PyPI. The installed code then runs
  in every tool, so it is as trusted as PyPI's yt-dlp and gallery-dl releases.
  **Reset to image versions** goes back to the versions that were checked into
  the image.
- The **webhook** posts job summaries (tool, status, params, output folder) to
  the URL you configure. Point it only at a service you control or trust with
  that information.

## Reporting vulnerabilities

See [SECURITY.md](../SECURITY.md).
