CREATE TABLE IF NOT EXISTS plugin_operator_desired_state (
    plugin_id           text        PRIMARY KEY,
    revision            BIGSERIAL   NOT NULL,
    version             text        NOT NULL DEFAULT '',
    bundle_sha256       text        NOT NULL DEFAULT '',
    permissions_sha256  text        NOT NULL DEFAULT '',
    database_tier       text        NOT NULL DEFAULT 'none',
    enabled             boolean     NOT NULL DEFAULT false,
    consent_approved    boolean     NOT NULL DEFAULT false,
    privileged_approved boolean     NOT NULL DEFAULT false,
    desired_json        jsonb       NOT NULL DEFAULT '{}'::jsonb,
    updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_plugin_operator_desired_state_rev ON plugin_operator_desired_state (revision);
