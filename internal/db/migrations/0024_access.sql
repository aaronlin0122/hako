-- What a friend may do with each kind of content: 0 nothing, 1 use it on
-- the site, 2 also download its files; can_r18 lets them see what is
-- marked R18. They replace can_watch_anime. Friends keep what they had:
-- anime as far as they could watch it, and resources, which everyone could
-- browse and download, with both. Invites carry the same.

ALTER TABLE users ADD COLUMN anime_access INTEGER NOT NULL DEFAULT 0 CHECK (anime_access BETWEEN 0 AND 2);
ALTER TABLE users ADD COLUMN resources_access INTEGER NOT NULL DEFAULT 0 CHECK (resources_access BETWEEN 0 AND 2);
ALTER TABLE users ADD COLUMN can_r18 INTEGER NOT NULL DEFAULT 0;
UPDATE users SET anime_access = can_watch_anime, resources_access = 2;
ALTER TABLE users DROP COLUMN can_watch_anime;

ALTER TABLE invites ADD COLUMN anime_access INTEGER NOT NULL DEFAULT 0 CHECK (anime_access BETWEEN 0 AND 2);
ALTER TABLE invites ADD COLUMN resources_access INTEGER NOT NULL DEFAULT 0 CHECK (resources_access BETWEEN 0 AND 2);
ALTER TABLE invites ADD COLUMN can_r18 INTEGER NOT NULL DEFAULT 0;
UPDATE invites SET anime_access = can_watch_anime, resources_access = 2;
ALTER TABLE invites DROP COLUMN can_watch_anime;
