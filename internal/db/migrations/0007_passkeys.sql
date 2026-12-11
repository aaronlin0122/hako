-- Passkeys (WebAuthn). The user handle an authenticator stores is random,
-- not the account id; it is made with the account's first passkey.
ALTER TABLE users ADD COLUMN passkey_handle BLOB;
CREATE UNIQUE INDEX users_passkey_handle ON users (passkey_handle);

CREATE TABLE passkeys (
    id            INTEGER PRIMARY KEY,
    user_id       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Chosen by the user, e.g. "iPhone".
    name          TEXT    NOT NULL,
    -- The site it belongs to: the public host or localhost. A passkey only
    -- works on the site it was made on.
    rp_id         TEXT    NOT NULL,
    credential_id BLOB    NOT NULL UNIQUE,
    -- The public key and counters, as go-webauthn's Credential in JSON.
    credential    TEXT    NOT NULL,
    created_at    INTEGER NOT NULL,
    last_used_at  INTEGER
);
CREATE INDEX passkeys_user ON passkeys (user_id);
