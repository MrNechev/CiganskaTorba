-- +goose Up
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) WITHOUT ROWID;

CREATE TABLE sessions (
    id           TEXT PRIMARY KEY,          -- sha256(token), hex
    created_at   INTEGER NOT NULL,          -- unix ms
    expires_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    ip           TEXT NOT NULL DEFAULT '',
    user_agent   TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;
CREATE INDEX sessions_expires ON sessions (expires_at);

CREATE TABLE login_attempts (
    ip TEXT NOT NULL,
    at INTEGER NOT NULL
);
CREATE INDEX login_attempts_ip_at ON login_attempts (ip, at);

CREATE TABLE api_tokens (
    id           INTEGER PRIMARY KEY,
    name         TEXT NOT NULL,
    hash         TEXT NOT NULL UNIQUE,      -- sha256(token), hex
    prefix       TEXT NOT NULL,             -- first characters, for display
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER
);

CREATE TABLE bookmarks (
    id         INTEGER PRIMARY KEY,
    root       TEXT NOT NULL,
    rel        TEXT NOT NULL,
    label      TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    UNIQUE (root, rel)
);

-- +goose Down
DROP TABLE bookmarks;
DROP TABLE api_tokens;
DROP TABLE login_attempts;
DROP TABLE sessions;
DROP TABLE settings;
