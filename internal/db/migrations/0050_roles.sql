-- 身分組 (roles): what a friend may do comes from their roles, as on
-- Discord. A role only grants: a friend may do whatever any of their roles
-- lets them. The base role, with no name of its own (the site words it),
-- is every friend's: it lets them download every kind of content, and
-- nothing more. The admin may do everything whatever their roles say.
--
-- Each kind's access is 0 hidden, 1 use it on the site, 2 also download.
-- upload_quota_bytes counts only in a role that lets its friends upload;
-- 0 means no limit. A friend's quota is the largest their roles give, or
-- their own upload_quota_override when set.
--
-- The permissions kept on each friend and invite go: friends now have the
-- base role alone (the owner had none when this shipped), and an invite
-- gives roles.

CREATE TABLE roles (
    id                 INTEGER PRIMARY KEY,
    name               TEXT    NOT NULL COLLATE NOCASE,
    base               INTEGER NOT NULL DEFAULT 0 CHECK (base IN (0, 1)),
    anime_access       INTEGER NOT NULL DEFAULT 0 CHECK (anime_access BETWEEN 0 AND 2),
    manga_access       INTEGER NOT NULL DEFAULT 0 CHECK (manga_access BETWEEN 0 AND 2),
    resources_access   INTEGER NOT NULL DEFAULT 0 CHECK (resources_access BETWEEN 0 AND 2),
    can_r18            INTEGER NOT NULL DEFAULT 0,
    can_upload         INTEGER NOT NULL DEFAULT 0,
    upload_quota_bytes INTEGER NOT NULL DEFAULT 0 CHECK (upload_quota_bytes >= 0),
    -- On their own uploads: make folders, rename, move and set categories;
    -- delete to the trash; publish without review; make share links.
    can_organize       INTEGER NOT NULL DEFAULT 0,
    can_trash          INTEGER NOT NULL DEFAULT 0,
    skip_review        INTEGER NOT NULL DEFAULT 0,
    can_share          INTEGER NOT NULL DEFAULT 0,
    created_at         INTEGER NOT NULL
);
CREATE UNIQUE INDEX roles_name ON roles (name) WHERE base = 0;
CREATE UNIQUE INDEX roles_one_base ON roles (base) WHERE base = 1;

INSERT INTO roles (name, base, anime_access, manga_access, resources_access, created_at)
VALUES ('', 1, 2, 2, 2, unixepoch());

CREATE TABLE user_roles (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id INTEGER NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
) WITHOUT ROWID;
CREATE INDEX user_roles_role ON user_roles (role_id);

CREATE TABLE invite_roles (
    invite_id INTEGER NOT NULL REFERENCES invites (id) ON DELETE CASCADE,
    role_id   INTEGER NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    PRIMARY KEY (invite_id, role_id)
) WITHOUT ROWID;

ALTER TABLE users ADD COLUMN upload_quota_override INTEGER CHECK (upload_quota_override >= 0);
ALTER TABLE users DROP COLUMN anime_access;
ALTER TABLE users DROP COLUMN manga_access;
ALTER TABLE users DROP COLUMN resources_access;
ALTER TABLE users DROP COLUMN can_r18;
ALTER TABLE users DROP COLUMN can_upload;
ALTER TABLE users DROP COLUMN upload_quota_bytes;

ALTER TABLE invites DROP COLUMN anime_access;
ALTER TABLE invites DROP COLUMN manga_access;
ALTER TABLE invites DROP COLUMN resources_access;
ALTER TABLE invites DROP COLUMN can_r18;
ALTER TABLE invites DROP COLUMN can_upload;
ALTER TABLE invites DROP COLUMN upload_quota_bytes;

-- What each account may do: its roles together, the base role included.
CREATE VIEW user_permissions AS
SELECT u.id AS user_id,
    MAX(r.anime_access) AS anime_access,
    MAX(r.manga_access) AS manga_access,
    MAX(r.resources_access) AS resources_access,
    MAX(r.can_r18) AS can_r18,
    MAX(r.can_upload) AS can_upload,
    COALESCE(u.upload_quota_override,
        CASE WHEN MIN(CASE WHEN r.can_upload THEN r.upload_quota_bytes END) = 0 THEN 0
            ELSE MAX(CASE WHEN r.can_upload THEN r.upload_quota_bytes END) END,
        0) AS upload_quota_bytes,
    MAX(r.can_organize) AS can_organize,
    MAX(r.can_trash) AS can_trash,
    MAX(r.skip_review) AS skip_review,
    MAX(r.can_share) AS can_share
FROM users u
JOIN roles r ON r.base = 1 OR r.id IN (SELECT role_id FROM user_roles WHERE user_id = u.id)
GROUP BY u.id;
