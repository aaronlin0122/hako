-- A failed or queued resource import outlived its resource, and a new
-- resource given the same id would take its files. Removing a resource now
-- takes its imports with it, as removing a work or a series does.
DROP TRIGGER resources_removed;
CREATE TRIGGER resources_removed AFTER DELETE ON resources BEGIN
    DELETE FROM share_links WHERE target_kind = 'resource' AND target_id = OLD.id;
    DELETE FROM jobs WHERE kind = 'resource.import' AND status <> 'running'
        AND json_extract(payload, '$.resourceId') = OLD.id;
END;
DELETE FROM jobs WHERE kind = 'resource.import' AND status <> 'running'
    AND json_extract(payload, '$.resourceId') NOT IN (SELECT id FROM resources);
