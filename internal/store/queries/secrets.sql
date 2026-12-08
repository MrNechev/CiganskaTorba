-- name: UpsertSecret :exec
INSERT INTO secrets (name, type, ciphertext, size, expires_at, login_cookie, cookie_domains, created_at, updated_at, updated_via)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (name) DO UPDATE SET
    type = excluded.type,
    ciphertext = excluded.ciphertext,
    size = excluded.size,
    expires_at = excluded.expires_at,
    login_cookie = excluded.login_cookie,
    cookie_domains = excluded.cookie_domains,
    updated_at = excluded.updated_at,
    updated_via = excluded.updated_via;

-- name: GetSecret :one
SELECT * FROM secrets WHERE name = ?;

-- name: ListSecrets :many
SELECT name, type, size, expires_at, login_cookie, cookie_domains, created_at, updated_at, updated_via, last_used_at, last_used_job_id
FROM secrets ORDER BY name;

-- name: SecretExists :one
SELECT COUNT(*) FROM secrets WHERE name = ?;

-- name: DeleteSecret :execrows
DELETE FROM secrets WHERE name = ?;

-- name: TouchSecret :exec
UPDATE secrets SET last_used_at = ?, last_used_job_id = ? WHERE name = ?;
