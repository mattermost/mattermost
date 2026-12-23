-- Drop the per-object-type attribute views. Upgraded code reads attributes from
-- PropertyValues directly, projecting a value that names a deleted option the way
-- 000246 did, and answers subject searches from each node's in-memory search index.
--
-- Servers still running a release that reads UserAttributeView or
-- ChannelAttributeView fail every access check that needs a subject once these
-- are gone, so this ships only in a release after the one that stopped reading
-- them. AttributeView, kept by 000242 for 11.10, is left alone.

DROP MATERIALIZED VIEW IF EXISTS UserAttributeView;
DROP MATERIALIZED VIEW IF EXISTS ChannelAttributeView;
