-- A job keeps what it works on (a work's or resource's name), not a worded
-- title: the client words the kind.
UPDATE jobs SET title = substr(title, 8) WHERE kind = 'anime.import' AND title LIKE 'import %';
UPDATE jobs SET title = substr(title, 17) WHERE kind = 'resource.import' AND title LIKE 'import resource %';
UPDATE jobs SET title = '' WHERE kind = 'media.analyze';
ALTER TABLE jobs RENAME COLUMN title TO subject;
