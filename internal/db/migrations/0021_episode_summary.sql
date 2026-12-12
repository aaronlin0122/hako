-- What happens in an episode, in Chinese: TMDB's Traditional Chinese, else
-- Bangumi's where it is Chinese. Filled at the next daily refresh.
ALTER TABLE episodes ADD COLUMN summary TEXT NOT NULL DEFAULT '';
