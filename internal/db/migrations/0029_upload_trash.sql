-- What a user uploaded and then deleted. It lies in the trash for 30 days,
-- and counts against the user's upload quota until the trash lets it go.
CREATE TABLE upload_trash (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    size_bytes INTEGER NOT NULL,
    deleted_at INTEGER NOT NULL
);
CREATE INDEX upload_trash_user ON upload_trash (user_id);
