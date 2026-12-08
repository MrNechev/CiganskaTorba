-- +goose Up
CREATE TABLE secrets (
    name             TEXT PRIMARY KEY,
    type             TEXT NOT NULL,              -- file | value
    ciphertext       BLOB NOT NULL,              -- AES-256-GCM, nonce prepended, AAD = name
    size             INTEGER NOT NULL DEFAULT 0, -- plaintext bytes
    expires_at       INTEGER,                    -- login cookie expiry (unix ms), when known
    login_cookie     TEXT NOT NULL DEFAULT '',   -- which cookie expires_at refers to
    cookie_domains   TEXT NOT NULL DEFAULT '',   -- comma-separated, for cookie files
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL,
    updated_via      TEXT NOT NULL DEFAULT '',   -- ui | token:<name>
    last_used_at     INTEGER,
    last_used_job_id INTEGER
);

-- +goose Down
DROP TABLE secrets;
