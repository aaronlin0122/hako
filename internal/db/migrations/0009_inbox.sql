-- Things in the library's anime and files folders that the admin chose to
-- leave out of 待整理. path is relative to the library root, '/'-separated,
-- e.g. 'anime/舊番備份'. A row whose path is gone is removed on the next scan.
CREATE TABLE inbox_skipped (
    path       TEXT    PRIMARY KEY COLLATE NOCASE,
    skipped_at INTEGER NOT NULL
);
