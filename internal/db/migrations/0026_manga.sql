-- Manga: series, their volumes (one file or folder each, read online from
-- pages made smaller), and how far each user has read. Friends get manga
-- to read online, as new friends get every kind; the admin can let them
-- download it too.

ALTER TABLE users ADD COLUMN manga_access INTEGER NOT NULL DEFAULT 0 CHECK (manga_access BETWEEN 0 AND 2);
ALTER TABLE invites ADD COLUMN manga_access INTEGER NOT NULL DEFAULT 0 CHECK (manga_access BETWEEN 0 AND 2);
UPDATE users SET manga_access = 1;
UPDATE invites SET manga_access = 1;

CREATE TABLE manga (
    id             INTEGER PRIMARY KEY,
    -- NULL for a series entered by hand.
    bangumi_id     INTEGER UNIQUE,
    title          TEXT    NOT NULL,
    original_title TEXT    NOT NULL DEFAULT '',
    summary        TEXT    NOT NULL DEFAULT '',
    authors        TEXT    NOT NULL DEFAULT '',
    -- YYYY-MM-DD it began, '' if unknown.
    date           TEXT    NOT NULL DEFAULT '',
    -- Volumes Bangumi lists, 0 if unknown.
    total_volumes  INTEGER NOT NULL DEFAULT 0,
    -- Folder name under <library>/漫畫.
    folder         TEXT    NOT NULL UNIQUE,
    has_cover      INTEGER NOT NULL DEFAULT 0,
    -- Unix time the cover last changed, so its URL does.
    cover_at       INTEGER NOT NULL DEFAULT 0,
    r18            INTEGER NOT NULL DEFAULT 0 CHECK (r18 IN (0, 1)),
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL
);

CREATE TABLE manga_volumes (
    id          INTEGER PRIMARY KEY,
    manga_id    INTEGER NOT NULL REFERENCES manga (id) ON DELETE CASCADE,
    -- The volume's number when its name gives one; NULL sorts it by name.
    number      REAL,
    -- The file's or folder's name without extension.
    name        TEXT    NOT NULL,
    -- File or folder relative to <library>/漫畫, '/'-separated.
    path        TEXT    NOT NULL UNIQUE,
    format      TEXT    NOT NULL CHECK (format IN ('zip', 'rar', 'folder', 'pdf', 'epub')),
    size_bytes  INTEGER NOT NULL,
    storage     TEXT    NOT NULL CHECK (storage IN ('hardlink', 'symlink', 'copy', 'move', 'mixed')),
    source_path TEXT    NOT NULL DEFAULT '',
    -- Pages of the view; 0 until it is made.
    pages       INTEGER NOT NULL DEFAULT 0,
    view        TEXT    NOT NULL DEFAULT 'pending' CHECK (view IN ('pending', 'ready', 'failed')),
    -- Why the view could not be made: an error code.
    view_error  TEXT    NOT NULL DEFAULT '',
    -- Unix time the view was made, so page URLs change with it.
    view_at     INTEGER NOT NULL DEFAULT 0,
    added_at    INTEGER NOT NULL
);
CREATE INDEX manga_volumes_manga ON manga_volumes (manga_id);

CREATE TABLE manga_progress (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    volume_id  INTEGER NOT NULL REFERENCES manga_volumes (id) ON DELETE CASCADE,
    -- The page open last, from 0.
    page       INTEGER NOT NULL,
    finished   INTEGER NOT NULL DEFAULT 0,
    -- Unix milliseconds.
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, volume_id)
);
CREATE INDEX manga_progress_recent ON manga_progress (user_id, updated_at DESC);
