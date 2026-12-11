-- An episode can have several subtitle files beside its video, as fansub
-- releases ship Traditional and Simplified Chinese side by side. They move
-- from episodes.subtitle_path to a table of their own.

CREATE TABLE episode_subtitles (
    episode_id INTEGER NOT NULL REFERENCES episodes (id) ON DELETE CASCADE,
    -- Order the player offers them in, from 0.
    position   INTEGER NOT NULL,
    -- Relative to <library>/anime, with / separators.
    path       TEXT    NOT NULL,
    PRIMARY KEY (episode_id, position)
);

INSERT INTO episode_subtitles (episode_id, position, path)
SELECT id, 0, subtitle_path FROM episodes WHERE subtitle_path IS NOT NULL AND subtitle_path <> '';

ALTER TABLE episodes DROP COLUMN subtitle_path;
