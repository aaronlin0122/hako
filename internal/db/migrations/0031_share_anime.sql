-- Share links open an anime work too, to watch online and, if the link
-- allows, to save its episodes. SQLite cannot change a CHECK, so the table is
-- made again; nothing refers to it.
CREATE TABLE share_links_new (
    id               INTEGER PRIMARY KEY,
    -- SHA-256 of the token in the link; the token itself is never stored.
    token_hash       BLOB    NOT NULL UNIQUE,
    -- What the link opens.
    target_kind      TEXT    NOT NULL CHECK (target_kind IN ('resource', 'manga', 'anime')),
    target_id        INTEGER NOT NULL,
    -- Argon2id hash; NULL when the link has no password.
    password_hash    TEXT,
    created_by       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at       INTEGER NOT NULL,
    -- NULL: never expires.
    expires_at       INTEGER,
    revoked_at       INTEGER,
    -- NULL for a link made before downloads were counted.
    downloads        INTEGER DEFAULT 0,
    last_download_at INTEGER,
    -- 0: what it opens can be read or watched online but not saved.
    can_download     INTEGER NOT NULL DEFAULT 1 CHECK (can_download IN (0, 1))
);
INSERT INTO share_links_new (id, token_hash, target_kind, target_id, password_hash, created_by, created_at,
        expires_at, revoked_at, downloads, last_download_at, can_download)
    SELECT id, token_hash, target_kind, target_id, password_hash, created_by, created_at,
        expires_at, revoked_at, downloads, last_download_at, can_download FROM share_links;
DROP TABLE share_links;
ALTER TABLE share_links_new RENAME TO share_links;
CREATE INDEX share_links_target ON share_links (target_kind, target_id);
