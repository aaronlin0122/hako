-- How many times hako stopped without warning while the job ran. A job
-- that brings hako down every time is failed after a few, instead of
-- taking it down again at every start.
ALTER TABLE jobs ADD COLUMN crashes INTEGER NOT NULL DEFAULT 0;
