-- Storyboard cues named their sheets by the signed-in address, which share
-- links cannot load. Analysis makes them again, named relative to the cue
-- file, for every episode on the next start.
UPDATE episode_media SET has_storyboard = 0;
