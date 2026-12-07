-- morph:nontransactional
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_emoji_normalizedname
    ON emoji (normalizedname varchar_pattern_ops);
