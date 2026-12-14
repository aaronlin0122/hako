-- The file's last-modified time as the browser gave it, in milliseconds,
-- 0 when unknown. An upload is taken up again only by the same file: one
-- of the same name and size but another time starts over.
ALTER TABLE uploads ADD COLUMN modified_ms INTEGER NOT NULL DEFAULT 0;
