ALTER TABLE Channels ADD COLUMN IF NOT EXISTS DefaultUserRestriction varchar(32);
ALTER TABLE Channels ADD COLUMN IF NOT EXISTS DefaultGuestRestriction varchar(32);
