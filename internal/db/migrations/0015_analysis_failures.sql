-- Episodes whose file could not be analyzed, and the file as it was then.
-- Analysis skips them until the file changes, so a broken file is not
-- read again at every start.

CREATE TABLE analysis_failures (
    episode_id INTEGER PRIMARY KEY REFERENCES episodes (id) ON DELETE CASCADE,
    file_size  INTEGER NOT NULL,
    -- Modification time in Unix nanoseconds.
    file_mtime INTEGER NOT NULL,
    failed_at  INTEGER NOT NULL
);
