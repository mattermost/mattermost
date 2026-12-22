CREATE UNLOGGED TABLE IF NOT EXISTS plugin_cache_counters (
    pg_slug    text        NOT NULL,
    cache_key  text        NOT NULL,
    val        bigint      NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (pg_slug, cache_key)
);
-- concurrentIndex:ignore the table is new and empty
CREATE INDEX IF NOT EXISTS idx_plugin_cache_counters_exp
    ON plugin_cache_counters (expires_at);
