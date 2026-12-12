-- The accents are now red, blue and pink. Vermilion, the old default,
-- becomes red; teal and purple, the other cool colours, become blue.
UPDATE settings
SET value = CASE value WHEN 'vermilion' THEN 'red' ELSE 'blue' END
WHERE key = 'accent' AND value IN ('vermilion', 'teal', 'purple');
