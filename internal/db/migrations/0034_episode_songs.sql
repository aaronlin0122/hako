-- The opening and ending songs found by ear: each episode's first and last
-- minutes are fingerprinted, and a stretch of sound it shares with the
-- work's other episodes is its opening or ending. Used where the file has
-- no chapter named for one. A row is stale when the file's size or
-- modification time no longer match.

CREATE TABLE episode_songs (
    episode_id    INTEGER PRIMARY KEY REFERENCES episodes (id) ON DELETE CASCADE,
    file_size     INTEGER NOT NULL,
    -- Modification time in Unix nanoseconds.
    file_mtime    INTEGER NOT NULL,
    -- audioprint hashes, 4 bytes each, little-endian, of the audio from
    -- the start and from tail_start seconds; empty for a file too short or
    -- without sound.
    head          BLOB    NOT NULL,
    tail          BLOB    NOT NULL,
    tail_start    REAL    NOT NULL,
    -- 1 until the work's episodes have been compared again since.
    pending       INTEGER NOT NULL DEFAULT 1,
    opening_start REAL,
    opening_end   REAL,
    -- The opening may be skipped without asking: it is as long as the
    -- work's other openings, not a part of the song over the story.
    opening_auto  INTEGER NOT NULL DEFAULT 0,
    ending_start  REAL,
    ending_end    REAL
);
