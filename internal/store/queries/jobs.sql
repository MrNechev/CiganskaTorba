-- name: CreateJob :one
INSERT INTO jobs (tool_slug, tool_version_hash, params_json, out_root, out_base_rel, out_rel, out_path, status,
                  created_at, parent_job_id, trigger, dedup_scope, options_json)
VALUES (?, ?, ?, ?, ?, ?, ?, 'queued', ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetJob :one
SELECT * FROM jobs WHERE id = ?;

-- name: ListJobsByStatus :many
SELECT * FROM jobs WHERE status = ? ORDER BY id;

-- name: SetJobLogPath :exec
UPDATE jobs SET log_path = ? WHERE id = ?;

-- name: StartJob :exec
UPDATE jobs SET status = 'running', started_at = ?, log_path = ? WHERE id = ? AND status = 'queued';

-- name: FinishJob :exec
UPDATE jobs SET status = ?, exit_code = ?, error = ?, finished_at = ?, resume_token = ?,
                progress_done = ?, progress_total = ?, progress_label = ?
WHERE id = ?;

-- name: CancelQueuedJob :execrows
UPDATE jobs SET status = 'cancelled', finished_at = ?, error = 'cancelled before start'
WHERE id = ? AND status = 'queued';

-- name: FailInterruptedJobs :execrows
UPDATE jobs SET status = 'failed', finished_at = ?, error = 'interrupted: the server restarted while the job was running'
WHERE status = 'running';

-- name: UpdateJobProgress :exec
UPDATE jobs SET progress_done = ?, progress_total = ?, progress_label = ? WHERE id = ?;

-- name: SetJobResumeToken :exec
UPDATE jobs SET resume_token = ? WHERE id = ?;

-- name: AddJobFile :exec
INSERT INTO job_files (job_id, path, size, created_at) VALUES (?, ?, ?, ?)
ON CONFLICT (job_id, path) DO UPDATE SET size = excluded.size;

-- name: ListJobFiles :many
SELECT * FROM job_files WHERE job_id = ? ORDER BY created_at, path;

-- name: CountJobFiles :one
SELECT count(*) FROM job_files WHERE job_id = ?;

-- name: DeleteJob :exec
DELETE FROM jobs WHERE id = ?;

-- name: LastJobForTool :one
SELECT * FROM jobs WHERE tool_slug = ? ORDER BY id DESC LIMIT 1;

-- name: RecentJobs :many
SELECT * FROM jobs ORDER BY id DESC LIMIT ?;

-- name: ActiveJobs :many
SELECT * FROM jobs WHERE status IN ('queued', 'running') ORDER BY id;
