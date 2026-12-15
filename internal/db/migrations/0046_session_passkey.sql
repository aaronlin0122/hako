-- The passkey a session was signed in with: removing the passkey, as when
-- it may have been taken, ends the sessions it started.
ALTER TABLE sessions ADD COLUMN passkey_id INTEGER REFERENCES passkeys (id) ON DELETE CASCADE;
