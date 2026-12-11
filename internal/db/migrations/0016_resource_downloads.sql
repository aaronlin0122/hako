-- How many times a resource was downloaded: each file download that starts
-- from the beginning, and each ZIP, by members and through share links.
ALTER TABLE resources ADD COLUMN downloads INTEGER NOT NULL DEFAULT 0;
