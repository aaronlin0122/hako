-- A resource's size and file count are read from this index alone, not
-- from a lookup per file, which costs seconds once art books hold tens of
-- thousands of files.
CREATE INDEX resource_files_size ON resource_files (resource_id, size_bytes);

-- Removing an episode or a volume removes its progress: without these,
-- each one scans every user's progress.
CREATE INDEX watch_progress_episode ON watch_progress (episode_id);
CREATE INDEX manga_progress_volume ON manga_progress (volume_id);
