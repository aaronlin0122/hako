-- Series a user took out of continue reading, and when (Unix milliseconds,
-- like manga_progress.updated_at). Reading the series again after that
-- brings it back; nothing of the progress is deleted.
CREATE TABLE manga_continue_hidden (
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    manga_id  INTEGER NOT NULL REFERENCES manga (id) ON DELETE CASCADE,
    hidden_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, manga_id)
);
