ALTER TABLE Channels ADD COLUMN IF NOT EXISTS DefaultUserReadOnly boolean;
ALTER TABLE Channels ADD COLUMN IF NOT EXISTS DefaultGuestReadOnly boolean;
