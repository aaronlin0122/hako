-- Works and resources marked R18 are hidden from those who may not see
-- them; users who may choose whether R18 covers start blurred.
ALTER TABLE works ADD COLUMN r18 INTEGER NOT NULL DEFAULT 0 CHECK (r18 IN (0, 1));
ALTER TABLE resources ADD COLUMN r18 INTEGER NOT NULL DEFAULT 0 CHECK (r18 IN (0, 1));
ALTER TABLE users ADD COLUMN blur_r18 INTEGER NOT NULL DEFAULT 1 CHECK (blur_r18 IN (0, 1));
