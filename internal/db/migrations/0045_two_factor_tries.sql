-- Wrong codes sent to turn two-step verification on with the key being set
-- up: past a few, the key is dropped and setup starts again with the
-- password, so a session taken over cannot guess its way in.
ALTER TABLE two_factor ADD COLUMN setup_tries INTEGER NOT NULL DEFAULT 0;
