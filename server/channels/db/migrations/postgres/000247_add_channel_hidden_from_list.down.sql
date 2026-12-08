DROP INDEX IF EXISTS idx_channels_hidden_from_list;

ALTER TABLE channels DROP COLUMN IF EXISTS hiddenfromchannellist;
