-- Works a user took out of continue watching, and when (Unix milliseconds,
-- like watch_progress.updated_at). Watching the work again after that
-- brings it back; nothing of the progress is deleted.
CREATE TABLE continue_hidden (
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    work_id   INTEGER NOT NULL REFERENCES works (id) ON DELETE CASCADE,
    hidden_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, work_id)
);
