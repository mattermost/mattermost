CREATE TABLE IF NOT EXISTS plugin_durable_kv (
    pg_slug    text        NOT NULL,
    kv_key     text        NOT NULL,
    val        bytea       NOT NULL,
    expires_at timestamptz NULL,
    PRIMARY KEY (pg_slug, kv_key)
);
-- concurrentIndex:ignore the table is new and empty
CREATE INDEX IF NOT EXISTS idx_plugin_durable_kv_exp
    ON plugin_durable_kv (expires_at) WHERE expires_at IS NOT NULL;
