ALTER TABLE channels ADD COLUMN IF NOT EXISTS hiddenfromchannellist BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_channels_hidden_from_list ON channels (hiddenfromchannellist) WHERE hiddenfromchannellist = TRUE;
