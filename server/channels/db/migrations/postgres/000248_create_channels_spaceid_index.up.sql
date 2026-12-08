-- morph:nontransactional
-- Listing the children of a space reads only channels that belong to one, so
-- channels outside any space are left out of the index.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_channels_spaceid ON Channels (SpaceId) WHERE SpaceId <> '';
