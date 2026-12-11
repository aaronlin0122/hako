-- Files coming in through the browser in pieces. The bytes so far are in
-- <library>/.hako/partial/<id> until the last piece arrives. A row left
-- untouched for a day is removed with its file.
CREATE TABLE uploads (
    id             INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: a stale tab must not write into a newer upload
    resource_id    INTEGER NOT NULL REFERENCES resources (id) ON DELETE CASCADE,
    user_id        INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Path inside the resource, '/'-separated, as cleanName left it.
    name           TEXT    NOT NULL,
    size_bytes     INTEGER NOT NULL,
    received_bytes INTEGER NOT NULL DEFAULT 0,
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL,
    UNIQUE (resource_id, name)
);
CREATE INDEX uploads_user ON uploads (user_id);
