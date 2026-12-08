-- name: CreateSession :exec
INSERT INTO sessions (id, created_at, expires_at, last_seen_at, ip, user_agent)
VALUES (?, ?, ?, ?, ?, ?);

-- name: GetSession :one
SELECT * FROM sessions WHERE id = ?;

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = ?;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at < ?;

-- name: RecordLoginFailure :exec
INSERT INTO login_attempts (ip, at) VALUES (?, ?);

-- name: RecentLoginFailures :many
SELECT at FROM login_attempts WHERE ip = ? AND at >= ? ORDER BY at;

-- name: ClearLoginFailures :exec
DELETE FROM login_attempts WHERE ip = ?;

-- name: DeleteOldLoginFailures :exec
DELETE FROM login_attempts WHERE at < ?;

-- name: CreateAPIToken :one
INSERT INTO api_tokens (name, hash, prefix, created_at) VALUES (?, ?, ?, ?)
RETURNING *;

-- name: ListAPITokens :many
SELECT * FROM api_tokens ORDER BY created_at DESC;

-- name: GetAPITokenByHash :one
SELECT * FROM api_tokens WHERE hash = ?;

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = ? WHERE id = ?;

-- name: DeleteAPIToken :execrows
DELETE FROM api_tokens WHERE id = ?;
