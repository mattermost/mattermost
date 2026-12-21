CREATE TABLE IF NOT EXISTS plugin_approvals (
    plugin_id                 text        NOT NULL,
    permissions_sha256        text        NOT NULL,
    state                     text        NOT NULL DEFAULT 'approved',
    tier                      text        NOT NULL,
    isolation_level           text        NOT NULL DEFAULT 'none',
    approved_by               text        NOT NULL DEFAULT '',
    approved_at               timestamptz NOT NULL DEFAULT now(),
    expires_at                timestamptz NULL,
    revoked                   boolean     NOT NULL DEFAULT false,
    privileged_acknowledged   boolean     NOT NULL DEFAULT false,
    granted_scopes            jsonb       NOT NULL DEFAULT '[]'::jsonb,
    acknowledged_capabilities jsonb       NOT NULL DEFAULT '[]'::jsonb,
    approval_source           text        NOT NULL DEFAULT '',
    bundle_or_image_digest    text        NOT NULL DEFAULT '',
    signature_verified        boolean     NOT NULL DEFAULT false,
    reason                    text        NOT NULL DEFAULT '',
    PRIMARY KEY (plugin_id, permissions_sha256)
);
CREATE INDEX IF NOT EXISTS idx_plugin_approvals_plugin_id ON plugin_approvals (plugin_id);
CREATE INDEX IF NOT EXISTS idx_plugin_approvals_state ON plugin_approvals (state);
