-- morph:nontransactional
-- Matches postSearchTextExpr in channels/store/sqlstore/post_store.go. Postgres only
-- uses an expression index when the query expression matches it textually, so the two
-- must be changed together. LEFT bounds the Props contribution so that oversized
-- attachment titles cannot push to_tsvector past its limit and fail the INSERT.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_posts_search_txt ON posts USING gin (to_tsvector('english', COALESCE(message, '') || ' ' || LEFT(COALESCE(jsonb_path_query_array(props, '$.attachments[*].title')::text, ''), 65536)));
