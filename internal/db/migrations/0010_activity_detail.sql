-- What an access log entry says beyond its subject, as JSON values the web
-- client words in the reader's language: a login method, an episode number,
-- login lifetimes. Entries written before this keep their worded subject,
-- except login methods, which are turned into values here.
ALTER TABLE activity ADD COLUMN detail TEXT NOT NULL DEFAULT '';

UPDATE activity SET detail = '{"method":"passkey"}', subject = ''
    WHERE action IN ('login', 'login_failed', 'login_locked') AND subject = '通行金鑰';
UPDATE activity SET detail = '{"method":"two_factor"}', subject = ''
    WHERE action IN ('login', 'login_failed', 'login_locked') AND subject IN ('兩步驟驗證', '驗證碼');
