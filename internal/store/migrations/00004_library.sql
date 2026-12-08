-- +goose Up
-- A folder whose files count as a tool's output. Folders may nest; a file
-- belongs to the deepest folder that contains it.
CREATE TABLE library_folders (
    id              INTEGER PRIMARY KEY,
    root            TEXT NOT NULL,
    rel             TEXT NOT NULL,              -- relative to the root; '' = the root itself
    tool_slug       TEXT NOT NULL,
    recursive       INTEGER NOT NULL DEFAULT 1,
    auto_linked     INTEGER NOT NULL DEFAULT 0, -- 1 = linked because a job wrote there
    created_at      INTEGER NOT NULL,
    last_scan_at    INTEGER,
    last_scan_ms    INTEGER,
    last_scan_error TEXT NOT NULL DEFAULT '',
    UNIQUE (root, rel)
);

-- Every file seen in a library folder.
CREATE TABLE library_files (
    id            INTEGER PRIMARY KEY,
    folder_id     INTEGER NOT NULL REFERENCES library_folders (id) ON DELETE CASCADE,
    root          TEXT NOT NULL,
    path          TEXT NOT NULL,              -- relative to the root
    size          INTEGER NOT NULL,
    mtime         INTEGER NOT NULL,           -- unix ms
    state         TEXT NOT NULL,              -- present | missing | forgotten | unrecognised
    platform      TEXT NOT NULL DEFAULT '',
    item_id       TEXT NOT NULL DEFAULT '',
    part          INTEGER NOT NULL DEFAULT 0,
    job_id        INTEGER,
    first_seen_at INTEGER NOT NULL,
    last_seen_at  INTEGER NOT NULL,
    UNIQUE (root, path)
);
CREATE INDEX library_files_item ON library_files (platform, item_id, part);
CREATE INDEX library_files_folder ON library_files (folder_id, state);

-- Items known to be downloaded without a recognisable file: imported from a
-- yt-dlp archive.txt, or read back from a job's archive.
CREATE TABLE library_marks (
    root       TEXT NOT NULL,
    dir        TEXT NOT NULL,                 -- folder the entry applies to, relative to the root
    folder_id  INTEGER NOT NULL REFERENCES library_folders (id) ON DELETE CASCADE,
    platform   TEXT NOT NULL,
    item_id    TEXT NOT NULL,
    part       INTEGER NOT NULL,
    source     TEXT NOT NULL,                 -- 'job' or the archive file's path
    job_id     INTEGER,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (root, dir, platform, item_id, part)
);
CREATE INDEX library_marks_item ON library_marks (platform, item_id, part);

-- Entries of legacy gallery-dl archives that can't be mapped to items
-- (keyed by media_id): kept for the record only.
CREATE TABLE legacy_archive_entries (
    folder_id INTEGER NOT NULL REFERENCES library_folders (id) ON DELETE CASCADE,
    source    TEXT NOT NULL,
    entry     TEXT NOT NULL,
    PRIMARY KEY (folder_id, entry)
);

-- +goose Down
DROP TABLE legacy_archive_entries;
DROP TABLE library_marks;
DROP TABLE library_files;
DROP TABLE library_folders;
