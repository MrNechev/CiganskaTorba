# Installation

CiganskaTorba ships as one Docker image, `ghcr.io/mrnechev/ciganskatorba`,
for `linux/amd64` and `linux/arm64`.

## 1. Compose file and `.env`

```sh
mkdir -p ciganskatorba/config && cd ciganskatorba
curl -fsSLo docker-compose.yml https://raw.githubusercontent.com/MrNechev/CiganskaTorba/main/deploy/docker-compose.example.yml
curl -fsSLo .env https://raw.githubusercontent.com/MrNechev/CiganskaTorba/main/deploy/.env.example
```

Edit `.env`: set `CT_USERNAME` and `CT_PASSWORD` (or `CT_PASSWORD_HASH`, see
below). The app **refuses to start** without one of them; there are no default
credentials. Every variable is described in [configuration.md](configuration.md).
Keep comments on their own lines in `.env`: Docker reads `KEY=   # text` as the
value `# text`, and the app refuses to start on such values.

Create `./config` yourself, as in the commands above, before the first start.
If Docker creates it, it belongs to root and the app (running as `PUID`) can't
write to it. It then stops with a message telling you which `chown` to run.

## 2. Mounts: `/config` and roots under `/data`

| Container path | Purpose |
|---|---|
| `/config` | App state: SQLite database, imported tools, encrypted secrets, job logs, toolbox overlay. Back it up. |
| `/data/<name>` | A **root**. Every directory mounted directly below `/data` appears in the folder picker under `<name>`. Any child folder of a root can be chosen as an output or input folder. |

Mount big directories (a whole disk array is fine) and pick sub-folders in the
UI. The app makes no assumptions about host paths.

```yaml
    volumes:
      - ./config:/config
      - /path/to/your/array:/data/array
      - /path/to/archive:/data/archive:ro   # read-only roots are shown locked, never offered as output
```

On SELinux hosts (Fedora, RHEL …) append `:z` to every mount.

## 3. User and permissions

The container runs as `user: "${PUID}:${PGID}"`. Files created by tools belong to
that user, so set `PUID`/`PGID` to the owner of your media folders (`id -u`,
`id -g`). `./config` must be writable by that user.

## 4. Start

```sh
docker compose up -d
docker compose logs -f
```

Open `http://<server>:8080`. To bind only to a LAN or Tailscale address, use
`"192.168.0.10:8080:8080"` in `ports:`.

## Password hash instead of a plain password

```sh
docker run --rm -i ghcr.io/mrnechev/ciganskatorba:latest hash-password <<< 'my password'
```

Put the output in `.env` **in single quotes** (it contains `$`):
`CT_PASSWORD_HASH='$argon2id$v=19$...'` and remove `CT_PASSWORD`. bcrypt hashes
(`$2b$...`) work too.

## Upgrading

```sh
docker compose pull && docker compose up -d
```

Database migrations run automatically on start. Pin a major version tag (`:1`)
to get fixes and features without breaking changes. Downloaders (yt-dlp,
gallery-dl) can also be updated in place from **Settings → Toolbox**.

## Reverse proxies and Tailscale Serve

If you put the app behind a proxy that changes the `Host` header, add the
public origin to `CT_TRUSTED_ORIGINS` (e.g. `https://box.tailnet.ts.net`),
otherwise state-changing requests are rejected by the CSRF check.
