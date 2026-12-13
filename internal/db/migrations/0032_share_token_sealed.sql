-- A link's token sealed with the data folder's key, so whoever made the link
-- can copy it again later. NULL for links made before it was kept: their
-- token was only ever shown once.
ALTER TABLE share_links ADD COLUMN token_sealed BLOB;
