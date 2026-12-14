-- A fingerprint of the file's first and last bytes, made by the browser;
-- empty when unknown. An upload is taken up again only by the same file:
-- one of the same name and size but other bytes starts over.
ALTER TABLE uploads ADD COLUMN sample TEXT NOT NULL DEFAULT '';
