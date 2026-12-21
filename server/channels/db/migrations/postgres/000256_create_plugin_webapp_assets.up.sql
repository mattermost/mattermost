CREATE TABLE IF NOT EXISTS plugin_webapp_assets (
    plugin_id     text        NOT NULL,
    asset_hash    text        NOT NULL,
    version       text        NOT NULL DEFAULT '',
    file_path     text        NOT NULL,
    active        boolean     NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    activated_at  timestamptz NULL,
    PRIMARY KEY (plugin_id, asset_hash)
);
CREATE INDEX IF NOT EXISTS idx_plugin_webapp_assets_active ON plugin_webapp_assets (plugin_id) WHERE active = true;
