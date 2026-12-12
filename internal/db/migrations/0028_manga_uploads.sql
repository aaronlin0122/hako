-- A friend's manga upload: sent like a resource, but waiting for the admin
-- to import it into the manga library rather than to publish it here. Its
-- category stays 'book' and means nothing.
ALTER TABLE resources ADD COLUMN manga INTEGER NOT NULL DEFAULT 0 CHECK (manga IN (0, 1));
