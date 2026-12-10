-- What ffprobe found in each episode's file, and which preview images have
-- been made from it. A row is stale when the file's size or modification
-- time no longer match.

CREATE TABLE episode_media (
    episode_id     INTEGER PRIMARY KEY REFERENCES episodes (id) ON DELETE CASCADE,
    file_size      INTEGER NOT NULL,
    -- Modification time in Unix nanoseconds.
    file_mtime     INTEGER NOT NULL,
    -- media.Info as JSON: streams, attached fonts, keyframe times.
    info           TEXT    NOT NULL,
    has_thumbnail  INTEGER NOT NULL DEFAULT 0,
    has_storyboard INTEGER NOT NULL DEFAULT 0,
    analyzed_at    INTEGER NOT NULL
);
