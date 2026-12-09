-- morph:nontransactional
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_channels_hidden_from_list ON channels (hiddenfromchannellist) WHERE hiddenfromchannellist = TRUE;
