-- name: GetToolSettings :one
SELECT * FROM tool_settings WHERE tool_slug = ?;

-- name: ListToolSettings :many
SELECT * FROM tool_settings ORDER BY tool_slug;

-- name: UpsertToolSettings :exec
INSERT INTO tool_settings (tool_slug, default_root, default_rel, dedup_scope, pinned, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (tool_slug) DO UPDATE SET
    default_root = excluded.default_root,
    default_rel = excluded.default_rel,
    dedup_scope = excluded.dedup_scope,
    pinned = excluded.pinned,
    updated_at = excluded.updated_at;

-- name: DeleteToolSettings :exec
DELETE FROM tool_settings WHERE tool_slug = ?;

-- name: ListSchedules :many
SELECT * FROM schedules ORDER BY name COLLATE NOCASE, id;

-- name: GetSchedule :one
SELECT * FROM schedules WHERE id = ?;

-- name: CreateSchedule :one
INSERT INTO schedules (name, tool_slug, cron, params_json, out_root, out_rel, dedup_scope, options_json, enabled, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateSchedule :one
UPDATE schedules SET name = ?, cron = ?, params_json = ?, out_root = ?, out_rel = ?, dedup_scope = ?,
    options_json = ?, enabled = ?, updated_at = ?, last_error = ''
WHERE id = ?
RETURNING *;

-- name: SetScheduleEnabled :execrows
UPDATE schedules SET enabled = ?, updated_at = ? WHERE id = ?;

-- name: RecordScheduleRun :exec
UPDATE schedules SET last_run_at = ?, last_run_job_id = ?, last_error = ? WHERE id = ?;

-- name: DeleteSchedule :execrows
DELETE FROM schedules WHERE id = ?;

-- name: SetJobSchedule :exec
UPDATE jobs SET schedule_id = ? WHERE id = ?;
