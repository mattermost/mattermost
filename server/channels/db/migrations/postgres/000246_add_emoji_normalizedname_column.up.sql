ALTER TABLE emoji
ADD COLUMN IF NOT EXISTS normalizedname varchar(64) DEFAULT '';

-- emoji table is usually small, so full table update
UPDATE emoji
SET normalizedname = REPLACE(REPLACE(REPLACE(LOWER(name), ' ', '_'), '+', '_'), '-', '_');
