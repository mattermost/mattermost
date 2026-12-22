CREATE TABLE IF NOT EXISTS plugin_hook_filters (
    plugin_id      text        NOT NULL,
    hook_name      text        NOT NULL,
    revision       bigint      NOT NULL DEFAULT 1,
    channel_ids    jsonb       NOT NULL DEFAULT '[]'::jsonb,
    dynamic_filter jsonb       NOT NULL DEFAULT '{}'::jsonb,
    static_filter  jsonb       NOT NULL DEFAULT '{}'::jsonb,
    use_dynamic    boolean     NOT NULL DEFAULT true,
    fail_policy    text        NOT NULL DEFAULT 'fail_open',
    suspended      boolean     NOT NULL DEFAULT false,
    privileged     boolean     NOT NULL DEFAULT false,
    is_auth_hook   boolean     NOT NULL DEFAULT false,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (plugin_id, hook_name)
);
