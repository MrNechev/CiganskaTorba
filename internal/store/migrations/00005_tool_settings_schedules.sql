-- +goose Up
-- Per-tool defaults chosen by the user (Settings → Tools, or "save as
-- default" in the run form).
CREATE TABLE tool_settings (
    tool_slug    TEXT PRIMARY KEY,
    default_root TEXT NOT NULL DEFAULT '',
    default_rel  TEXT NOT NULL DEFAULT '',
    dedup_scope  TEXT NOT NULL DEFAULT '',   -- '' = the manifest's default
    pinned       INTEGER NOT NULL DEFAULT 0,
    updated_at   INTEGER NOT NULL
);

-- A tool run repeated on a cron schedule.
CREATE TABLE schedules (
    id              INTEGER PRIMARY KEY,
    name            TEXT NOT NULL DEFAULT '',
    tool_slug       TEXT NOT NULL,
    cron            TEXT NOT NULL,
    params_json     TEXT NOT NULL DEFAULT '{}',
    out_root        TEXT NOT NULL DEFAULT '',
    out_rel         TEXT NOT NULL DEFAULT '',
    dedup_scope     TEXT NOT NULL DEFAULT '',
    options_json    TEXT NOT NULL DEFAULT '{}',
    enabled         INTEGER NOT NULL DEFAULT 1,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL,
    last_run_at     INTEGER,
    last_run_job_id INTEGER REFERENCES jobs (id) ON DELETE SET NULL,
    last_error      TEXT NOT NULL DEFAULT ''
);

ALTER TABLE jobs ADD COLUMN schedule_id INTEGER REFERENCES schedules (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE jobs DROP COLUMN schedule_id;
DROP TABLE schedules;
DROP TABLE tool_settings;
