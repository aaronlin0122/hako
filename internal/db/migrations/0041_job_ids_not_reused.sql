-- Job ids are never used twice: a stale page's Retry or Dismiss, or an
-- import page still asking after its job, must not reach a newer job that
-- took a cleared one's id. The same table again, with AUTOINCREMENT.
CREATE TABLE jobs_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    kind        TEXT    NOT NULL,
    -- Shown to the admin, e.g. "匯入 葬送的芙莉蓮".
    subject     TEXT    NOT NULL,
    payload     TEXT    NOT NULL,
    status      TEXT    NOT NULL CHECK (status IN ('queued', 'running', 'done', 'failed')),
    done_units  INTEGER NOT NULL DEFAULT 0,
    total_units INTEGER NOT NULL DEFAULT 0,
    error       TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    started_at  INTEGER,
    finished_at INTEGER
);
INSERT INTO jobs_new (id, kind, subject, payload, status, done_units, total_units, error, created_at, started_at, finished_at)
    SELECT id, kind, subject, payload, status, done_units, total_units, error, created_at, started_at, finished_at FROM jobs;
DROP TABLE jobs;
-- Triggers on works, manga and resources clear their jobs; between the
-- drop and the rename they name a table that is not there, which only the
-- legacy rename lets pass. They work on the new table as they did.
PRAGMA legacy_alter_table = ON;
ALTER TABLE jobs_new RENAME TO jobs;
PRAGMA legacy_alter_table = OFF;
CREATE INDEX jobs_status ON jobs (status, id);
