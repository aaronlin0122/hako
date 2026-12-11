-- Two-step verification with an authenticator app (TOTP).
CREATE TABLE two_factor (
    user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    -- The TOTP key, sealed with the server's key file (secret.Box).
    sealed_key BLOB    NOT NULL,
    -- NULL while being set up: the key was shown, no code confirmed yet.
    enabled_at INTEGER,
    -- The last 30-second step a code was accepted for, so a code works once.
    last_step  INTEGER NOT NULL DEFAULT 0
);

-- One-time codes for when the phone is lost. SHA-256 of the normalized code.
CREATE TABLE recovery_codes (
    id        INTEGER PRIMARY KEY,
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash BLOB    NOT NULL,
    used_at   INTEGER
);
CREATE INDEX recovery_codes_user ON recovery_codes (user_id);

-- A password accepted, waiting for the second step. The browser holds the
-- token; only its SHA-256 is kept.
CREATE TABLE login_challenges (
    token_hash BLOB    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL,
    attempts   INTEGER NOT NULL DEFAULT 0
);
