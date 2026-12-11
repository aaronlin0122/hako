-- Storyboard tiles grew from 160 to 320 pixels wide. Analysis makes them
-- again for every episode on the next start.
UPDATE episode_media SET has_storyboard = 0;
