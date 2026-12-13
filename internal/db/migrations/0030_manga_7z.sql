-- A manga volume can be a 7z too. SQLite cannot change a CHECK, so the
-- table is made again. Dropping the old one deletes the reading progress
-- that refers to it, so the progress is kept aside and put back.
CREATE TEMP TABLE manga_progress_kept AS SELECT * FROM manga_progress;

CREATE TABLE manga_volumes_new (
    id          INTEGER PRIMARY KEY,
    manga_id    INTEGER NOT NULL REFERENCES manga (id) ON DELETE CASCADE,
    -- The volume's number when its name gives one; NULL sorts it by name.
    number      REAL,
    -- The file's or folder's name without extension.
    name        TEXT    NOT NULL,
    -- File or folder relative to <library>/漫畫, '/'-separated.
    path        TEXT    NOT NULL UNIQUE,
    format      TEXT    NOT NULL CHECK (format IN ('zip', 'rar', '7z', 'folder', 'pdf', 'epub')),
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
INSERT INTO manga_volumes_new SELECT * FROM manga_volumes;
DROP TABLE manga_volumes;
ALTER TABLE manga_volumes_new RENAME TO manga_volumes;
CREATE INDEX manga_volumes_manga ON manga_volumes (manga_id);

INSERT INTO manga_progress SELECT * FROM manga_progress_kept;
DROP TABLE manga_progress_kept;
