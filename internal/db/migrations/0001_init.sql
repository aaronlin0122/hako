-- Times are Unix seconds (UTC).

CREATE TABLE users (
    id                 INTEGER PRIMARY KEY,
    username           TEXT    NOT NULL UNIQUE,
    display_name       TEXT    NOT NULL,
    password_hash      TEXT    NOT NULL,
    role               TEXT    NOT NULL CHECK (role IN ('admin', 'friend')),
    can_watch_anime    INTEGER NOT NULL DEFAULT 0,
    can_upload         INTEGER NOT NULL DEFAULT 0,
    -- 0 means no limit.
    upload_quota_bytes INTEGER NOT NULL DEFAULT 0,
    disabled_at        INTEGER,
    created_at         INTEGER NOT NULL,
    last_login_at      INTEGER
);

CREATE TABLE sessions (
    id           INTEGER PRIMARY KEY,
    -- SHA-256 of the cookie value; the value itself is never stored.
    token_hash   BLOB    NOT NULL UNIQUE,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL,
    user_agent   TEXT    NOT NULL DEFAULT '',
    ip           TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX sessions_user ON sessions (user_id);

CREATE TABLE invites (
    id                 INTEGER PRIMARY KEY,
    token_hash         BLOB    NOT NULL UNIQUE,
    note               TEXT    NOT NULL DEFAULT '',
    can_watch_anime    INTEGER NOT NULL,
    can_upload         INTEGER NOT NULL,
    upload_quota_bytes INTEGER NOT NULL,
    created_by         INTEGER NOT NULL REFERENCES users (id),
    created_at         INTEGER NOT NULL,
    expires_at         INTEGER NOT NULL,
    used_at            INTEGER,
    used_by            INTEGER REFERENCES users (id),
    revoked_at         INTEGER
);

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
