-- SQLite may give a new work, series or resource the id of one removed
-- before it, so a share link or a failed import left behind would open or
-- fill the new one. Removing the row now takes them with it, and what was
-- already left behind goes.
CREATE TRIGGER works_removed AFTER DELETE ON works BEGIN
    DELETE FROM share_links WHERE target_kind = 'anime' AND target_id = OLD.id;
    DELETE FROM jobs WHERE kind = 'anime.import' AND status <> 'running'
        AND json_extract(payload, '$.workId') = OLD.id;
END;
CREATE TRIGGER manga_removed AFTER DELETE ON manga BEGIN
    DELETE FROM share_links WHERE target_kind = 'manga' AND target_id = OLD.id;
    DELETE FROM jobs WHERE kind = 'manga.import' AND status <> 'running'
        AND json_extract(payload, '$.mangaId') = OLD.id;
END;
CREATE TRIGGER resources_removed AFTER DELETE ON resources BEGIN
    DELETE FROM share_links WHERE target_kind = 'resource' AND target_id = OLD.id;
END;
DELETE FROM share_links WHERE target_kind = 'anime' AND target_id NOT IN (SELECT id FROM works);
DELETE FROM share_links WHERE target_kind = 'manga' AND target_id NOT IN (SELECT id FROM manga);
DELETE FROM share_links WHERE target_kind = 'resource' AND target_id NOT IN (SELECT id FROM resources);
DELETE FROM jobs WHERE kind = 'anime.import' AND status <> 'running'
    AND json_extract(payload, '$.workId') NOT IN (SELECT id FROM works);
DELETE FROM jobs WHERE kind = 'manga.import' AND status <> 'running'
    AND json_extract(payload, '$.mangaId') NOT IN (SELECT id FROM manga);
