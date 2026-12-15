-- What the file browser put in the library's trash, and where it was, so
-- it can go back. The cleanup deletes both after 30 days.
CREATE TABLE trashed (
    id         INTEGER PRIMARY KEY,
    -- The entry under .hako/trash, relative to the library root,
    -- '/'-separated: <unix time>-files-<n>/<name>.
    trash_path TEXT    NOT NULL UNIQUE,
    -- Where it was, relative to the library root.
    original   TEXT    NOT NULL,
    is_dir     INTEGER NOT NULL CHECK (is_dir IN (0, 1)),
    size_bytes INTEGER NOT NULL,
    deleted_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
    deleted_at INTEGER NOT NULL
);
CREATE INDEX trashed_at ON trashed (deleted_at DESC);
