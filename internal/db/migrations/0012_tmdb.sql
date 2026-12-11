-- Traditional Chinese text from TMDB. A work remembers the TMDB show and
-- season (or film) it was matched with, whether its admin typed its title,
-- and when its text was last read again from Bangumi and TMDB.
ALTER TABLE works ADD COLUMN tmdb_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE works ADD COLUMN tmdb_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE works ADD COLUMN tmdb_season INTEGER NOT NULL DEFAULT 0;
-- Works imported before this kept Bangumi's Simplified Chinese title by
-- default, so they are not marked as typed: their next refresh replaces it.
ALTER TABLE works ADD COLUMN custom_title INTEGER NOT NULL DEFAULT 0;
ALTER TABLE works ADD COLUMN refreshed_at INTEGER NOT NULL DEFAULT 0;
