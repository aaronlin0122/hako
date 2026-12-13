-- A resource made public has one link that never expires, marked here: the
-- way into it for anyone who has the address. Making it private again
-- revokes the link.
ALTER TABLE share_links ADD COLUMN public INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX share_links_public ON share_links (target_kind, target_id) WHERE public = 1 AND revoked_at IS NULL;
