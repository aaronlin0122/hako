-- How often each share link was used to download, and when last: the same
-- downloads that count for the resource (a file from its start, a ZIP).
-- NULL for links made before counting began, whose count is not known.
ALTER TABLE share_links ADD COLUMN downloads INTEGER DEFAULT 0;
UPDATE share_links SET downloads = NULL;
ALTER TABLE share_links ADD COLUMN last_download_at INTEGER;
