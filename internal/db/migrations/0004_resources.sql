-- The resource area: files shared with friends, the share links that open
-- them to people without an account, and one-time password reset links.

CREATE TABLE resources (
    id            INTEGER PRIMARY KEY,
    title         TEXT    NOT NULL,
    category      TEXT    NOT NULL CHECK (category IN ('software', 'book', 'music', 'other')),
    description   TEXT    NOT NULL DEFAULT '',
    -- draft: files still being added; pending: waiting for the admin;
    -- published: in the resource area; rejected: kept a while, then deleted.
    status        TEXT    NOT NULL CHECK (status IN ('draft', 'pending', 'published', 'rejected')),
    -- Folder relative to the library root, '/'-separated:
    -- .hako/uploads/<id> until published, files/<category>/<title> after.
    folder        TEXT    NOT NULL UNIQUE,
    has_cover     INTEGER NOT NULL DEFAULT 0,
    created_by    INTEGER NOT NULL REFERENCES users (id),
    -- The uploader's note to the admin.
    note          TEXT    NOT NULL DEFAULT '',
    reject_reason TEXT    NOT NULL DEFAULT '',
    reviewed_by   INTEGER REFERENCES users (id),
    reviewed_at   INTEGER,
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    published_at  INTEGER
);
CREATE INDEX resources_status ON resources (status, published_at DESC);
CREATE INDEX resources_creator ON resources (created_by);

CREATE TABLE resource_files (
    id          INTEGER PRIMARY KEY,
    resource_id INTEGER NOT NULL REFERENCES resources (id) ON DELETE CASCADE,
    -- Path inside the resource folder, '/'-separated.
    name        TEXT    NOT NULL,
    size_bytes  INTEGER NOT NULL,
    -- upload: sent through the browser; the rest as for episodes.
    storage     TEXT    NOT NULL CHECK (storage IN ('upload', 'hardlink', 'symlink', 'copy', 'move')),
    source_path TEXT,
    added_at    INTEGER NOT NULL,
    UNIQUE (resource_id, name)
);

CREATE TABLE share_links (
    id            INTEGER PRIMARY KEY,
    -- SHA-256 of the token in the link; the token itself is never stored.
    token_hash    BLOB    NOT NULL UNIQUE,
    -- What the link opens. Only resources so far.
    target_kind   TEXT    NOT NULL CHECK (target_kind IN ('resource')),
    target_id     INTEGER NOT NULL,
    -- Argon2id hash; NULL when the link has no password.
    password_hash TEXT,
    created_by    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at    INTEGER NOT NULL,
    -- NULL: never expires.
    expires_at    INTEGER,
    revoked_at    INTEGER
);
CREATE INDEX share_links_target ON share_links (target_kind, target_id);

CREATE TABLE password_resets (
    id         INTEGER PRIMARY KEY,
    token_hash BLOB    NOT NULL UNIQUE,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_by INTEGER NOT NULL REFERENCES users (id),
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    used_at    INTEGER
);
