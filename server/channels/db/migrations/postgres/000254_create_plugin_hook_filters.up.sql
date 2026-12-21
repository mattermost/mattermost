CREATE TABLE IF NOT EXISTS plugin_hook_filters (
    plugin_id   text        NOT NULL,
    hook_name   text        NOT NULL,
    revision    bigint      NOT NULL DEFAULT 1,
    channel_ids jsonb       NOT NULL DEFAULT '[]'::jsonb,
    fail_policy text        NOT NULL DEFAULT 'fail_open',
    active      boolean     NOT NULL DEFAULT true,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (plugin_id, hook_name)
);
CREATE INDEX IF NOT EXISTS idx_plugin_hook_filters_plugin_id ON plugin_hook_filters (plugin_id);
