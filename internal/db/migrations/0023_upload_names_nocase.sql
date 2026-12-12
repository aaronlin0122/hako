-- Windows file names ignore case, so two uploads to one resource must not
-- differ only in case: they would end as one file listed twice. Of any such
-- pair already there the older is kept; the other's bytes go as an orphan.
DELETE FROM uploads WHERE EXISTS (SELECT 1 FROM uploads older
    WHERE older.resource_id = uploads.resource_id AND lower(older.name) = lower(uploads.name)
    AND older.id < uploads.id);
CREATE UNIQUE INDEX uploads_name_nocase ON uploads (resource_id, lower(name));
