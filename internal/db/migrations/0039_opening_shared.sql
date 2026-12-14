-- How many other episodes share an episode's opening found by ear. An
-- opening shared with only one (a recap, or music under one cold open) is
-- offered but not skipped without asking. Every work is compared again,
-- and until then nothing is skipped without asking.

ALTER TABLE episode_songs ADD COLUMN opening_shared INTEGER NOT NULL DEFAULT 0;

UPDATE episode_songs SET pending = 1, opening_auto = 0;
