-- Openings and endings found by ear before 0.164 were matched by rules that
-- let a recap carry an auto-skip into the story, from fingerprints early by
-- any delay of the sound; and before 0.173 a passing failure was kept as
-- sound with nothing in it. Each episode is heard and compared again on the
-- next run over the library, which every start makes. Until then what was
-- found is still offered, but nothing is skipped without asking.
UPDATE episode_songs SET file_size = -1, pending = 1, opening_auto = 0;
