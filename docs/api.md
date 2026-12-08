# API

All endpoints live under `/api/v1` and speak JSON. Errors look like
`{"error": "message", "fields": {"param": "message"}}`. Timestamps are RFC 3339.

## Authentication

The browser UI uses a session cookie (`ct_session`, `HttpOnly`,
`SameSite=Strict`). State-changing requests (`POST`, `PUT`, `DELETE`) with a
session cookie must carry a same-origin `Origin` or `Sec-Fetch-Site` header;
browsers do this automatically.

A few endpoints meant for automation also accept an API token created on the
Settings page: `Authorization: Bearer ct_…`. They are marked **(token)** below.

| Method & path | Description |
|---|---|
| `POST /auth/login` | `{"username","password"}` → sets the cookie. `429` + `Retry-After` when rate-limited. |
| `POST /auth/logout` | Ends the session. |
| `GET /auth/me` | `{"username","version","expires_at"}` or `401`. |
| `GET /healthz` | (outside `/api/v1`, no auth) `ok` when the database is reachable. |
| `GET /version` | `{"version","commit"}` (no auth). |

## Files and folders

Paths are always `{root, rel}`: a root name and a path relative to it. The
server rejects `..` and symlinks that leave the root.

| Method & path | Description |
|---|---|
| `GET /roots` | `{"data_dir", "roots": [{"name","path","writable"}]}` |
| `GET /fs/browse?root=&rel=&files=1` | Directory listing; directories first. `files=1` includes files. |
| `POST /fs/mkdir` | `{"root","rel","name"}` → `201 {"root","rel"}` |
| `POST /fs/resolve` | `{"path": "/data/array/x"}` (or `"array/x"`) → `{"root","rel","path","writable"}` |
| `GET /bookmarks` | List bookmarks. |
| `POST /bookmarks` | `{"root","rel","label"}`; upserts by folder. |
| `DELETE /bookmarks/{id}` | |

## Tools

| Method & path | Description |
|---|---|
| `GET /tools` | All tools, invalid ones included: `[{"slug","title","description","category","icon","lane","builtin","valid","error","hash","platform","default_scope","resumable","manifest","settings"}]`. `settings` is `{"default_out": {"root","rel"} \| null, "dedup_scope", "pinned"}`. |
| `GET /tools/{slug}` | `{"tool", "manifest_yaml", "script"}`. |
| `POST /tools/import` | `{"name","script","category"}` → `201` tool. The script must start with `#!`. |
| `POST /tools/reload` | Re-reads every tool folder from disk. |
| `POST /tools/validate` | `{"yaml"}` → `{"valid","problems":[…],"manifest"}`. Nothing is saved. |
| `PUT /tools/{slug}/manifest` | `{"yaml"}`: saves a user tool's manifest. `400 {"problems"}` if invalid, `403` for built-ins. |
| `DELETE /tools/{slug}` | Deletes a user tool's folder (and its settings). `403` for built-ins. |
| `POST /tools/{slug}/fork` | `{"title","slug"}` (both optional) → `201` the new tool. Copies the tool folder (built-in or user) to `/config/tools/<slug>`. The default slug is `<slug>-custom`, or one made from `title`. `400` if the given slug is taken or invalid. |
| `PUT /tools/{slug}/settings` | `{"default_out","dedup_scope","pinned"}` → the stored settings. `default_out` must be inside a mounted root (it is created on the first run if missing); `dedup_scope` is `""` (tool default), `folder`, `tool`, `platform` or `off`. |
| `POST /tools/{slug}/preflight` | Body as for `POST /jobs`. Reads item ids from the URLs among the params and looks them up in the library: `{"supported","scope","will_skip","items":[{"url","id","matches":[{"id","part","root","path","display","state","source","seen_at","job_id"}]}]}`. `supported` is false when the tool has no `library.url_id`. In the `folder` scope, without `out` nothing is looked up. With dedup `off` the whole platform is searched and `will_skip` is false. |

## Jobs

### Starting a job

`POST /jobs`

```json
{
  "tool": "youtube-video",
  "params": {
    "urls": "https://www.youtube.com/watch?v=jNQXAC9IVRw",
    "preset": "1080",
    "embed_metadata": true
  },
  "out": { "root": "media", "rel": "youtube" },
  "dedup_scope": "folder",
  "options": { "redownload_missing": false }
}
```

- `params` uses the param names from the manifest. `folder` params take
  `{"root","rel"}`. `multiselect` takes a list. `urls` takes either a
  newline-separated string or a list.
- `out` is required when the manifest has `output.required: true`. The tool's
  `output.subdir` is appended on the server.
- `dedup_scope` (`folder`, `tool`, `platform`, `off`) is optional. It defaults
  to the tool's `dedup.default_scope`.
- `options.redownload_missing` makes files deleted from disk not count as
  downloaded. `options.force` is a list of item ids to download even if they
  are known ("download anyway").

Responses:

- `201`: the job (see below). It starts as `queued`.
- `400 {"error", "fields": {"<param>": "message", "_output": "…", "_secret_<name>": "…"}}`
  when validation fails.

### Job object

```json
{
  "id": 12, "tool": "youtube-video", "tool_title": "YouTube video", "tool_version": "6d860b676ffaf060",
  "status": "succeeded", "exit_code": 0, "error": "",
  "created_at": "…", "started_at": "…", "finished_at": "…", "duration_ms": 5120,
  "params": { … },
  "out": { "root": "media", "base_rel": "youtube", "rel": "youtube", "path": "/data/media/youtube" },
  "trigger": "manual", "parent_job_id": null,
  "dedup_scope": "folder", "options": {},
  "progress": { "done": 0, "total": 0, "label": "" },
  "resume_token": "", "resumable": false,
  "files": 1, "log_size": 4211
}
```

`status` is one of `queued`, `running`, `succeeded`, `failed`, `cancelled` or
`stopped-resumable`. `trigger` is one of `manual`, `rerun`, `resume`, `schedule`
or `webhook`. Jobs started by a schedule also have `"schedule_id"` (otherwise
`null`).

### Endpoints

| Method & path | Description |
|---|---|
| `POST /jobs` | Start a job (above). |
| `GET /jobs` | History, newest first. Filters: `tool`, `status` (comma list), `q` (searches params, output folder and produced file names), `from` / `to` (`YYYY-MM-DD`), `page`, `per_page` (default 25, max 200). → `{"jobs","total","page","per_page"}` |
| `GET /jobs/{id}` | One job. |
| `GET /jobs/{id}/log` | The raw log (ANSI codes included, secrets masked). `?download=1` makes the browser save it as a file. |
| `GET /jobs/{id}/files` | Files reported with `::ct::file`: `[{"job_id","path","size","created_at"}]`. Paths are relative to the output folder when inside it. |
| `GET /jobs/{id}/events` | Live stream (SSE, below). |
| `POST /jobs/{id}/cancel` | Queued: cancelled at once. Running: `SIGTERM` to the process group, then `SIGKILL` after 10 s. |
| `POST /jobs/{id}/resume` | New job with the same params and the resume token. `409` if the job is not resumable. |
| `POST /jobs/{id}/rerun` | New job with the same params, output folder and options. |
| `GET /events` | Status and progress of **all** jobs (SSE). |

### Streaming a job

`GET /jobs/{id}/events?offset=0` is a
[Server-Sent Events](https://html.spec.whatwg.org/multipage/server-sent-events.html)
stream:

| Event | Data |
|---|---|
| `status` | Sent first, and again whenever the job changes state. Fields: `{"id","tool","status","exit_code","error","resumable",…}`. |
| `log` | `{"o": <byte offset>, "d": "<text>"}`. The event `id` is the end offset. Text is cut only at UTF-8 boundaries. |
| `progress` | `{"done","total","label"}` |
| `file` | `{"path","size"}` |
| `warn` | The message, as a JSON string. |
| `end` | The job is finished. The server closes the stream. |

The server first replays the stored log from `offset`, then switches to live
output, so nothing is lost or duplicated. `EventSource` reconnects
automatically with `Last-Event-ID`, which is used instead of `offset`.

```sh
curl -N -b cookies.txt http://localhost:8080/api/v1/jobs/12/events
```

## Library

See [Library and dedup](library-and-dedup.md) for the concepts.

| Method & path | Description |
|---|---|
| `GET /library/folders` | `[{"id","root","rel","tool","tool_title","platform","recursive","auto_linked","created_at","last_scan_at","last_scan_ms","last_scan_error","counts":{"present","missing","forgotten","unrecognised","archive_entries","legacy_entries"}}]` |
| `GET /library/folders/{id}` | One folder. |
| `POST /library/folders/{id}/rescan` | Scans now: `{"folder", "scan": {"files","new","changed","missing","unrecognised","duration_ms"}}`. |
| `DELETE /library/folders/{id}` | Removes the folder from the library (files stay on disk). `204`. |
| `GET /library/folders/{id}/unrecognised?limit=&offset=` | Files without an item id: `[{"path","display","size"}]`. |
| `POST /library/adopt/preview` | `{"root","rel","tool"}` (`tool` optional: best match). Nothing is changed: `{"root","rel","tool","total","recognised","unrecognised","samples":[{"path","id","part"}],"unrecognised_samples","tools":[{"tool","title","platform","recognised","samples"}],"archives":[{"path","kind","entries","mappable"}],"existing_folder_id"}`. |
| `POST /library/adopt` | `{"root","rel","tool","recursive"}` (`recursive` defaults to true) → `{"folder","scan","archive_entries_imported","legacy_entries_stored"}`. |
| `GET /library/items?q=&platform=&limit=` | Items whose id equals `q`, or whose file name or id contains it (case-insensitive): `[{"platform","id","files":[{"part","root","path","display","state","source","size","seen_at","job_id"}]}]`. `source` is `file` or `archive`. |
| `DELETE /library/items/{platform}/{id}` | Forget an item: its files become `forgotten` and its archive entries are dropped, so the next run downloads it again. `{"forgotten": n}`, or `404`. |
| `GET /library/stats` | `{"folders","items","by_platform":{…},"files","missing","unrecognised","bytes"}` |

## Schedules

| Method & path | Description |
|---|---|
| `GET /schedules` | `[schedule]`, ordered by name. |
| `POST /schedules` | `{"name","tool","cron","params","out","dedup_scope","options","enabled"}` → `201` schedule. Validated like `POST /jobs` (`400 {"error","fields"}`; `fields.cron` for a bad expression), except that missing secrets are allowed. `enabled` defaults to `true`; `name` defaults to the tool title. |
| `GET /schedules/{id}` | One schedule. |
| `PUT /schedules/{id}` | Same body as `POST` (`tool` is ignored) → schedule. |
| `PUT /schedules/{id}/enabled` | `{"enabled": bool}` → schedule. |
| `POST /schedules/{id}/run` | Starts a run now → `201` job. `409` while the previous run is still queued or running. |
| `DELETE /schedules/{id}` | `204`. Its jobs stay in the history. |

```json
{
  "id": 3, "name": "Saved posts, nightly", "tool": "instagram-saved", "tool_title": "Instagram saved",
  "cron": "0 3 * * *", "params": { … }, "out": { "root": "media", "rel": "instagram" },
  "dedup_scope": "", "options": {}, "enabled": true,
  "created_at": "…", "updated_at": "…", "next_run_at": "…",
  "last_run_at": "…", "last_run_job_id": 41, "last_run_status": "succeeded", "last_error": ""
}
```

`cron` takes five fields or a descriptor (`@daily`, `@every 6h`, at least
`1m`) in the container's time zone. See
[schedules](schedules-and-notifications.md#timing). `last_error` explains the
last skipped or failed start and is cleared by the next successful one.

## Toolbox and webhook

| Method & path | Description |
|---|---|
| `GET /toolbox` | `{"overlay_dir","overlay","packages":[{"name","image","overlay","active"}],"programs":[{"name","version"}],"update_tool","last_update","updating"}`. `last_update` is the latest job of the update tool, or `null`. |
| `POST /toolbox/update` | `{"pre": bool}` → `201` job of the **Update downloaders** tool. `409` while one is running. |
| `DELETE /toolbox/overlay` | Removes the overlay and returns the toolbox as above. `409` while an update is running. |
| `GET /settings/webhook` | `{"url","events","format","base_url"}`. `events` is `all` or `failures`; `format` is `json` or `text`. |
| `PUT /settings/webhook` | Same body → the stored settings. An empty `url` turns the webhook off. `400 {"fields"}` for an invalid URL or value. |
| `POST /settings/webhook/test` | Same body; sends a test notification with these settings (nothing is saved). `{"ok": true}`, or `502` with the error. |

The webhook body is described in [notifications](schedules-and-notifications.md#webhook).

## Secrets

Values are write-only: no endpoint returns them.

| Method & path | Description |
|---|---|
| `GET /secrets` | Stored secrets plus the ones tools declare but that aren't set: `{"secrets": [{"name","type","set","status","size","login_cookie","expires_at","cookie_domains","updated_at","updated_via","last_used_at","last_used_job_id","help","used_by":[{"slug","title","required"}]}]}`. `status` is `missing`, `ok`, `expiring` (login cookie expires within 7 days) or `expired`. |
| `PUT /secrets/{name}` **(token)** | `{"type": "file" \| "value", "value": "…"}` creates or replaces a secret (at most 1 MiB). `type` defaults to the type tools declare for the name, otherwise `file`. Returns `{"name","secret","warnings":[…]}`; warnings such as an expired login cookie don't prevent saving. `400` when the type contradicts the declared one. |
| `POST /secrets/{name}` **(token)** | Same as `PUT`. |
| `DELETE /secrets/{name}` | `204`, or `404`. |

## API tokens

| Method & path | Description |
|---|---|
| `GET /tokens` | `{"tokens": [{"id","name","prefix","created_at","last_used_at"}]}` |
| `POST /tokens` | `{"name"}` → `201 {"token": "ct_…", "info": {…}}`. The token is shown only in this response. |
| `DELETE /tokens/{id}` | Revokes a token. |

API tokens are accepted only by the endpoints marked **(token)**. Everything
else answers `401` to a bearer token.
