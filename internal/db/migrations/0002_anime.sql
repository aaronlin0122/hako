-- The anime library: works, their episodes, each user's progress, and the
-- background job queue that imports files.

CREATE TABLE works (
    id             INTEGER PRIMARY KEY,
    bangumi_id     INTEGER UNIQUE,
    title          TEXT    NOT NULL,
    original_title TEXT    NOT NULL DEFAULT '',
    summary        TEXT    NOT NULL DEFAULT '',
    -- YYYY-MM-DD of the first broadcast, '' if unknown.
    air_date       TEXT    NOT NULL DEFAULT '',
    total_episodes INTEGER NOT NULL DEFAULT 0,
    -- Folder name under <library>/anime, e.g. "葬送的芙莉蓮 (2023)".
    folder         TEXT    NOT NULL UNIQUE,
    has_poster     INTEGER NOT NULL DEFAULT 0,
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL
);

CREATE TABLE episodes (
    id               INTEGER PRIMARY KEY,
    work_id          INTEGER NOT NULL REFERENCES works (id) ON DELETE CASCADE,
    -- Episode number within the work; 12.5 for recap episodes.
    number           REAL    NOT NULL,
    title            TEXT    NOT NULL DEFAULT '',
    air_date         TEXT    NOT NULL DEFAULT '',
    duration_seconds INTEGER NOT NULL DEFAULT 0,
    -- Video file relative to <library>/anime; NULL until a file is imported.
    path             TEXT,
    size_bytes       INTEGER NOT NULL DEFAULT 0,
    subtitle_path    TEXT,
    -- How the file got there: hardlink, symlink, copy or move.
    storage          TEXT CHECK (storage IN ('hardlink', 'symlink', 'copy', 'move')),
    -- Where the file came from, kept for links and copies.
    source_path      TEXT,
    added_at         INTEGER,
    UNIQUE (work_id, number)
);

CREATE TABLE watch_progress (
    user_id          INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    episode_id       INTEGER NOT NULL REFERENCES episodes (id) ON DELETE CASCADE,
    position_seconds REAL    NOT NULL,
    duration_seconds REAL    NOT NULL,
    finished         INTEGER NOT NULL DEFAULT 0,
    -- Unix milliseconds: saves come seconds apart and order matters.
    updated_at       INTEGER NOT NULL,
    PRIMARY KEY (user_id, episode_id)
);
CREATE INDEX watch_progress_recent ON watch_progress (user_id, updated_at DESC);

CREATE TABLE jobs (
    id          INTEGER PRIMARY KEY,
    kind        TEXT    NOT NULL,
    -- Shown to the admin, e.g. "匯入 葬送的芙莉蓮".
    title       TEXT    NOT NULL,
    payload     TEXT    NOT NULL,
    status      TEXT    NOT NULL CHECK (status IN ('queued', 'running', 'done', 'failed')),
    done_units  INTEGER NOT NULL DEFAULT 0,
    total_units INTEGER NOT NULL DEFAULT 0,
    error       TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    started_at  INTEGER,
    finished_at INTEGER
);
CREATE INDEX jobs_status ON jobs (status, id);
