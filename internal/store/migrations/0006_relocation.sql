-- 1 if the post offers help with a visa or moving, 0 if not, and NULL until it
-- has been worked out from the description.
ALTER TABLE jobs ADD COLUMN relocation INTEGER;
