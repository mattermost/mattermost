-- morph:nontransactional
DROP INDEX CONCURRENTLY IF EXISTS idx_posts_message_txt;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_posts_message_txt ON posts USING gin(to_tsvector('english', translate(message, '<>', '  ')));
