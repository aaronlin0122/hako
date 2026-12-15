-- Music: folders tagged as albums where they are, their tracks, and each
-- account's playlists. Roles gain a level for it, the base role 下載 as for
-- every other category.

ALTER TABLE roles ADD COLUMN music_access INTEGER NOT NULL DEFAULT 0 CHECK (music_access BETWEEN 0 AND 2);
UPDATE roles SET music_access = 2 WHERE base = 1;

DROP VIEW user_permissions;
CREATE VIEW user_permissions AS
SELECT u.id AS user_id,
    MAX(r.anime_access) AS anime_access,
    MAX(r.manga_access) AS manga_access,
    MAX(r.resources_access) AS resources_access,
    MAX(r.music_access) AS music_access,
    MAX(r.can_r18) AS can_r18,
    MAX(r.can_upload) AS can_upload,
    COALESCE(u.upload_quota_override,
        CASE WHEN MIN(CASE WHEN r.can_upload THEN r.upload_quota_bytes END) = 0 THEN 0
            ELSE MAX(CASE WHEN r.can_upload THEN r.upload_quota_bytes END) END,
        0) AS upload_quota_bytes,
    MAX(r.can_organize) AS can_organize,
    MAX(r.can_trash) AS can_trash,
    MAX(r.skip_review) AS skip_review,
    MAX(r.can_share) AS can_share
FROM users u
JOIN roles r ON r.base = 1 OR r.id IN (SELECT role_id FROM user_roles WHERE user_id = u.id)
GROUP BY u.id;

-- An album is a folder of the library, relative to its root.
CREATE TABLE albums (
    id         INTEGER PRIMARY KEY,
    title      TEXT NOT NULL,
    artist     TEXT NOT NULL DEFAULT '',
    folder     TEXT NOT NULL,
    r18        INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX albums_folder ON albums (folder);

-- A track's path is relative to its album's folder: moving the album moves
-- nothing here.
CREATE TABLE tracks (
    id         INTEGER PRIMARY KEY,
    album_id   INTEGER NOT NULL REFERENCES albums (id) ON DELETE CASCADE,
    path       TEXT NOT NULL,
    title      TEXT NOT NULL,
    disc       INTEGER NOT NULL DEFAULT 0,
    number     INTEGER NOT NULL DEFAULT 0,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    UNIQUE (album_id, path)
);

CREATE TABLE playlists (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX playlists_user ON playlists (user_id);

CREATE TABLE playlist_tracks (
    playlist_id INTEGER NOT NULL REFERENCES playlists (id) ON DELETE CASCADE,
    position    INTEGER NOT NULL,
    track_id    INTEGER NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
    PRIMARY KEY (playlist_id, position)
);
CREATE INDEX playlist_tracks_track ON playlist_tracks (track_id);
