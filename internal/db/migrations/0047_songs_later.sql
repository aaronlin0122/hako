-- Before 0.200 only the first and last six minutes of an episode were
-- heard, missing an opening after a long cold open. Ten are heard now.
-- An episode where an opening or an ending was not found is heard again
-- on the next run over the library, which every start makes; one where
-- both were found keeps them, and its skips, as they are.
UPDATE episode_songs SET file_size = -1 WHERE opening_start IS NULL OR ending_start IS NULL;
