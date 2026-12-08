-- +goose Up
CREATE TABLE jobs (
    id                INTEGER PRIMARY KEY,
    tool_slug         TEXT NOT NULL,
    tool_version_hash TEXT NOT NULL DEFAULT '',
    params_json       TEXT NOT NULL DEFAULT '{}',
    out_root          TEXT NOT NULL DEFAULT '',
    out_base_rel      TEXT NOT NULL DEFAULT '',   -- folder chosen in the form
    out_rel           TEXT NOT NULL DEFAULT '',   -- chosen folder + rendered subdir
    out_path          TEXT NOT NULL DEFAULT '',   -- resolved absolute path at creation
    status            TEXT NOT NULL,              -- queued|running|succeeded|failed|cancelled|stopped-resumable
    exit_code         INTEGER,
    error             TEXT NOT NULL DEFAULT '',
    created_at        INTEGER NOT NULL,
    started_at        INTEGER,
    finished_at       INTEGER,
    log_path          TEXT NOT NULL DEFAULT '',
    resume_token      TEXT NOT NULL DEFAULT '',
    parent_job_id     INTEGER REFERENCES jobs (id) ON DELETE SET NULL,
    trigger           TEXT NOT NULL DEFAULT 'manual', -- manual|resume|rerun|schedule
    dedup_scope       TEXT NOT NULL DEFAULT 'off',
    options_json      TEXT NOT NULL DEFAULT '{}',
    progress_done     INTEGER NOT NULL DEFAULT 0,
    progress_total    INTEGER NOT NULL DEFAULT 0,
    progress_label    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX jobs_status ON jobs (status, id);
CREATE INDEX jobs_tool ON jobs (tool_slug, id);
CREATE INDEX jobs_created ON jobs (created_at);

CREATE TABLE job_files (
    job_id     INTEGER NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    path       TEXT NOT NULL,
    size       INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (job_id, path)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE job_files;
DROP TABLE jobs;
