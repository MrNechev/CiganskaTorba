-- name: GetSetting :one
SELECT value FROM settings WHERE key = ?;

-- name: SetSetting :exec
INSERT INTO settings (key, value) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: ListSettings :many
SELECT * FROM settings ORDER BY key;

-- name: ListBookmarks :many
SELECT * FROM bookmarks ORDER BY label COLLATE NOCASE;

-- name: CreateBookmark :one
INSERT INTO bookmarks (root, rel, label, created_at) VALUES (?, ?, ?, ?)
ON CONFLICT (root, rel) DO UPDATE SET label = excluded.label
RETURNING *;

-- name: DeleteBookmark :execrows
DELETE FROM bookmarks WHERE id = ?;
