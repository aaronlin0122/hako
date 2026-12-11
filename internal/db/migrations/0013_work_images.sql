-- Posters and backdrops from TMDB. A work records which TMDB files it shows
-- ('' poster: Bangumi's; '' backdrop: none), whether the admin chose them,
-- and when they last changed, which the image URLs carry to beat caches.
ALTER TABLE works ADD COLUMN poster_file TEXT NOT NULL DEFAULT '';
ALTER TABLE works ADD COLUMN backdrop_file TEXT NOT NULL DEFAULT '';
ALTER TABLE works ADD COLUMN custom_images INTEGER NOT NULL DEFAULT 0;
ALTER TABLE works ADD COLUMN images_at INTEGER NOT NULL DEFAULT 0;
