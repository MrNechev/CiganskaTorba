# CiganskaTorba

> *циганска торба* ("gypsy bag"): the bag you stuff everything into.

A self-hosted web app that **wraps your download scripts**, writes their output
**straight into your server's storage**, and **remembers what has already been
downloaded**, including files you copied onto the server before the app existed.

- **Built-in downloaders**: Instagram (saved posts, profiles, single posts),
  YouTube (videos, playlists as MP3) and anything gallery-dl supports.
- **Import any script** (bash, Python, …) and run it from the browser with a
  generated form, live coloured logs and full run history.
- **Output anywhere** under the directories you mount, so Immich, Nextcloud,
  Jellyfin and friends see the files immediately.
- **Never download twice**: a library index built from the files on disk feeds
  the downloaders' archives, and existing folders can be adopted.
- **Schedules and notifications**: cron schedules, pinned one-click tools,
  and a webhook (JSON or plain text, e.g. for ntfy) when jobs finish.
- **Edit and fork tools** in the browser (form or YAML, validated live), and
  **update yt-dlp / gallery-dl** in place when a site breaks.
- One Go binary with an embedded SvelteKit UI, in one Docker image that ships
  yt-dlp, gallery-dl, deno, ffmpeg, exiftool, ImageMagick and libheif.

![The run form of the built-in "YouTube playlist → MP3" tool](docs/images/run-form.png)

> [!WARNING]
> CiganskaTorba runs scripts on your server from a web page. That is remote
> code execution **as a feature**. Keep it on your LAN or tailnet and **never
> expose it to the public internet**. The container runs as an unprivileged
> user, has no Docker socket and can only reach what you mount into it.
> See [docs/security.md](docs/security.md).

## Quick start

```sh
mkdir -p ciganskatorba/config && cd ciganskatorba
curl -fsSLo docker-compose.yml https://raw.githubusercontent.com/MrNechev/CiganskaTorba/main/deploy/docker-compose.example.yml
curl -fsSLo .env https://raw.githubusercontent.com/MrNechev/CiganskaTorba/main/deploy/.env.example
# edit .env (password, PUID/PGID, TZ) and the /data mounts in docker-compose.yml
docker compose up -d
```

Open `http://<server>:8080` and log in with the credentials from `.env`.
Every directory you mount under `/data` shows up as a root in the folder picker.

Images: `ghcr.io/mrnechev/ciganskatorba` with tags `X.Y.Z`, `X.Y`, `X`, `latest`
(releases) and `edge` (main branch), for `linux/amd64` and `linux/arm64`.

## Documentation

| | |
|---|---|
| [Installation](docs/installation.md) | compose, mounts, permissions, upgrades |
| [Configuration](docs/configuration.md) | every `CT_*` variable, toolbox updates |
| [Built-in tools](docs/built-in-tools.md) | Instagram, YouTube and gallery-dl tools, resume |
| [Writing tools](docs/writing-tools.md) | importing scripts, the manifest editor, forking, the script contract |
| [Manifest reference](docs/manifest-reference.md) | every `tool.yaml` field |
| [Library & dedup](docs/library-and-dedup.md) | how "already downloaded" works, adopting folders |
| [Schedules & notifications](docs/schedules-and-notifications.md) | cron schedules, tool defaults, pinned tools, webhook |
| [Secrets & cookies](docs/secrets-and-cookies.md) | storing credentials, pushing browser cookies |
| [Reddit post downloader](contrib/reddit-post-downloader/README.md) | browser extension: every image/GIF/video of a Reddit post in one click |
| [API](docs/api.md) | REST + SSE endpoints |
| [Security](docs/security.md) | threat model and hardening |
| [Development](docs/development.md) | building and contributing |
| [Roadmap](ROADMAP.md) | ideas for future versions |

## License

[MIT](LICENSE)
