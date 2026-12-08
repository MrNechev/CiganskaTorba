-- name: CreateLibraryFolder :one
INSERT INTO library_folders (root, rel, tool_slug, recursive, auto_linked, created_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetLibraryFolder :one
SELECT * FROM library_folders WHERE id = ?;

-- name: GetLibraryFolderByPath :one
SELECT * FROM library_folders WHERE root = ? AND rel = ?;

-- name: ListLibraryFolders :many
SELECT * FROM library_folders ORDER BY root, rel;

-- name: UpdateLibraryFolderTool :exec
UPDATE library_folders SET tool_slug = ?, recursive = ?, auto_linked = ? WHERE id = ?;

-- name: DeleteLibraryFolder :execrows
DELETE FROM library_folders WHERE id = ?;

-- name: FinishLibraryScan :exec
UPDATE library_folders SET last_scan_at = ?, last_scan_ms = ?, last_scan_error = ? WHERE id = ?;

-- name: LibraryFolderCounts :many
SELECT folder_id, state, COUNT(*) AS n FROM library_files GROUP BY folder_id, state;

-- name: LibraryMarkCounts :many
SELECT folder_id, COUNT(*) AS n FROM library_marks GROUP BY folder_id;

-- name: LegacyEntryCounts :many
SELECT folder_id, COUNT(*) AS n FROM legacy_archive_entries GROUP BY folder_id;

-- name: UpsertLibraryFile :exec
INSERT INTO library_files (folder_id, root, path, size, mtime, state, platform, item_id, part, job_id, first_seen_at, last_seen_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (root, path) DO UPDATE SET
    folder_id = excluded.folder_id,
    size = excluded.size,
    mtime = excluded.mtime,
    state = excluded.state,
    platform = excluded.platform,
    item_id = excluded.item_id,
    part = excluded.part,
    job_id = COALESCE(excluded.job_id, library_files.job_id),
    last_seen_at = excluded.last_seen_at;

-- name: SetLibraryFileState :exec
UPDATE library_files SET state = ?, last_seen_at = ? WHERE id = ?;

-- name: DeleteLibraryFile :exec
DELETE FROM library_files WHERE id = ?;

-- name: UnrecognisedFiles :many
SELECT * FROM library_files WHERE folder_id = ? AND state = 'unrecognised' ORDER BY path LIMIT ? OFFSET ?;

-- name: ForgetItemFiles :execrows
UPDATE library_files SET state = 'forgotten' WHERE platform = ? AND item_id = ? AND state IN ('present', 'missing');

-- name: ForgetItemMarks :execrows
DELETE FROM library_marks WHERE platform = ? AND item_id = ?;

-- name: AddLibraryMark :exec
INSERT INTO library_marks (root, dir, folder_id, platform, item_id, part, source, job_id, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: AddLegacyEntry :exec
INSERT INTO legacy_archive_entries (folder_id, source, entry) VALUES (?, ?, ?) ON CONFLICT DO NOTHING;

-- name: DeleteFolderMarks :exec
DELETE FROM library_marks WHERE folder_id = ?;
