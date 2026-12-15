-- Works, episodes, series and volumes are stored relative to the library
-- root, as resources are, instead of to the anime and manga folders: they
-- can then sit anywhere in the library, and move with their folders.
UPDATE works SET folder = '動漫/' || folder;
UPDATE episodes SET path = '動漫/' || path WHERE path IS NOT NULL;
UPDATE episode_subtitles SET path = '動漫/' || path;
UPDATE manga SET folder = '漫畫/' || folder;
UPDATE manga_volumes SET path = '漫畫/' || path;
