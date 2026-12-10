-- Opening hako to the internet: login lockout and the access log.

-- Failed logins from the internet, per address ('ip:…') and per account
-- name ('user:…'). A row is forgotten a day after its last failure.
CREATE TABLE login_failures (
    key             TEXT PRIMARY KEY,
    failures        INTEGER NOT NULL,
    last_failure_at INTEGER NOT NULL,
    locked_until    INTEGER NOT NULL DEFAULT 0
);

-- Who did what, when, from where. Kept for a year.
CREATE TABLE activity (
    id      INTEGER PRIMARY KEY,
    at      INTEGER NOT NULL,
    -- NULL for guests with a share link and for failed logins.
    user_id INTEGER REFERENCES users (id) ON DELETE SET NULL,
    -- The display name at the time, the name typed at a failed login, or
    -- empty for a guest.
    actor   TEXT    NOT NULL DEFAULT '',
    ip      TEXT    NOT NULL DEFAULT '',
    origin  TEXT    NOT NULL,
    action  TEXT    NOT NULL,
    -- What it was about, as people read it: a title, an episode, a name.
    subject TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX activity_at ON activity (at);
CREATE INDEX activity_user ON activity (user_id, at);
