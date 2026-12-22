CREATE TABLE IF NOT EXISTS plugin_leases (
    plugin_id  text        NOT NULL,
    lease_key  text        NOT NULL,
    holder_id  text        NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (plugin_id, lease_key)
);
