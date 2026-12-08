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
