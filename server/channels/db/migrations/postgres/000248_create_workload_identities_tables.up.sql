CREATE TABLE IF NOT EXISTS wi_issuers (
    id VARCHAR(26) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    template VARCHAR(64) NOT NULL,
    issuer_url VARCHAR(512) NOT NULL UNIQUE,
    key_source_type VARCHAR(32) NOT NULL,
    jwks_url VARCHAR(512) NOT NULL DEFAULT '',
    uploaded_jwks TEXT NOT NULL DEFAULT '',
    allowed_algs JSONB NOT NULL DEFAULT '["RS256","ES256","PS256"]'::jsonb,
    default_audience VARCHAR(512) NOT NULL DEFAULT '',
    constraints JSONB NOT NULL DEFAULT '[]'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    last_tested_at BIGINT NOT NULL DEFAULT 0,
    last_test_error TEXT NOT NULL DEFAULT '',
    created_by VARCHAR(26) NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0,
    updated_at BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS wi_identities (
    id VARCHAR(26) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    status_reason TEXT NOT NULL DEFAULT '',
    degraded_since BIGINT NOT NULL DEFAULT 0,
    suspended_by_admin BOOLEAN NOT NULL DEFAULT FALSE,
    bot_user_id VARCHAR(26) NULL UNIQUE,
    labels JSONB NOT NULL DEFAULT '[]'::jsonb,
    expires_at BIGINT NOT NULL DEFAULT 0,
    tokens_revoked_before BIGINT NOT NULL DEFAULT 0,
    created_by VARCHAR(26) NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0,
    updated_at BIGINT NOT NULL DEFAULT 0,
    last_authenticated BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS wi_owners (
    identity_id VARCHAR(26) NOT NULL REFERENCES wi_identities(id) ON DELETE CASCADE,
    user_id VARCHAR(26) NOT NULL,
    added_by VARCHAR(26) NOT NULL DEFAULT '',
    added_at BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (identity_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_wi_owners_user_id ON wi_owners(user_id);

CREATE TABLE IF NOT EXISTS wi_auth_methods (
    id VARCHAR(26) PRIMARY KEY,
    identity_id VARCHAR(26) NOT NULL REFERENCES wi_identities(id) ON DELETE CASCADE,
    type VARCHAR(32) NOT NULL,
    name VARCHAR(255) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    expires_at BIGINT NOT NULL DEFAULT 0,
    created_by VARCHAR(26) NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0,
    updated_at BIGINT NOT NULL DEFAULT 0,
    last_used_at BIGINT NOT NULL DEFAULT 0,
    last_address VARCHAR(128) NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    use_count BIGINT NOT NULL DEFAULT 0,
    issuer_id VARCHAR(26) NULL REFERENCES wi_issuers(id) ON DELETE RESTRICT,
    config JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX IF NOT EXISTS idx_wi_auth_methods_identity_id ON wi_auth_methods(identity_id);
CREATE INDEX IF NOT EXISTS idx_wi_auth_methods_issuer_id ON wi_auth_methods(issuer_id);

CREATE TABLE IF NOT EXISTS wi_target_bindings (
    id VARCHAR(26) PRIMARY KEY,
    identity_id VARCHAR(26) NOT NULL REFERENCES wi_identities(id) ON DELETE CASCADE,
    kind VARCHAR(32) NOT NULL,
    target_ref VARCHAR(255) NOT NULL DEFAULT '',
    plugin_id VARCHAR(128) NOT NULL DEFAULT '',
    display_name VARCHAR(255) NOT NULL DEFAULT '',
    constraints JSONB NOT NULL DEFAULT '{}'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_by VARCHAR(26) NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0,
    updated_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_wi_target_bindings_identity_id ON wi_target_bindings(identity_id);
CREATE INDEX IF NOT EXISTS idx_wi_target_bindings_kind_ref ON wi_target_bindings(kind, target_ref);

CREATE TABLE IF NOT EXISTS wi_policies (
    id VARCHAR(26) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    position INT NOT NULL,
    mode VARCHAR(32) NOT NULL DEFAULT 'enforce',
    built_in BOOLEAN NOT NULL DEFAULT FALSE,
    applies_to JSONB NOT NULL DEFAULT '{}'::jsonb,
    allowed_method_types JSONB NOT NULL DEFAULT '[]'::jsonb,
    allowed_issuer_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    allowed_cidrs JSONB NOT NULL DEFAULT '[]'::jsonb,
    static_rules JSONB NOT NULL DEFAULT '{}'::jsonb,
    token_rules JSONB NOT NULL DEFAULT '{}'::jsonb,
    owner_rules JSONB NOT NULL DEFAULT '{}'::jsonb,
    allowed_target_kinds JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_by VARCHAR(26) NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL DEFAULT 0,
    updated_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_wi_policies_position ON wi_policies(position);

CREATE TABLE IF NOT EXISTS wi_issued_tokens (
    id VARCHAR(26) PRIMARY KEY,
    identity_id VARCHAR(26) NOT NULL REFERENCES wi_identities(id) ON DELETE CASCADE,
    method_id VARCHAR(26) NOT NULL DEFAULT '',
    target_binding_id VARCHAR(26) NOT NULL DEFAULT '',
    external_token_id VARCHAR(64) NOT NULL,
    bot_user_id VARCHAR(26) NOT NULL,
    issued_at BIGINT NOT NULL DEFAULT 0,
    expires_at BIGINT NOT NULL DEFAULT 0,
    revoked_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_wi_issued_tokens_identity_active ON wi_issued_tokens(identity_id, revoked_at, expires_at);

CREATE TABLE IF NOT EXISTS wi_activity_events (
    id VARCHAR(26) PRIMARY KEY,
    timestamp BIGINT NOT NULL,
    identity_id VARCHAR(26) NOT NULL DEFAULT '',
    identity_name VARCHAR(255) NOT NULL DEFAULT '',
    method_id VARCHAR(26) NOT NULL DEFAULT '',
    method_name VARCHAR(255) NOT NULL DEFAULT '',
    issuer_id VARCHAR(26) NOT NULL DEFAULT '',
    issuer_name VARCHAR(255) NOT NULL DEFAULT '',
    subject_truncated VARCHAR(128) NOT NULL DEFAULT '',
    target_kind VARCHAR(32) NOT NULL DEFAULT '',
    target_ref VARCHAR(255) NOT NULL DEFAULT '',
    result VARCHAR(32) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    policy_id VARCHAR(26) NOT NULL DEFAULT '',
    policy_name VARCHAR(255) NOT NULL DEFAULT '',
    address VARCHAR(128) NOT NULL DEFAULT '',
    count BIGINT NOT NULL DEFAULT 1,
    report_only_result VARCHAR(32) NOT NULL DEFAULT '',
    report_only_reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_wi_activity_events_timestamp ON wi_activity_events(timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_wi_activity_events_identity ON wi_activity_events(identity_id, timestamp DESC);

CREATE TABLE IF NOT EXISTS wi_replay_jti (
    issuer_id VARCHAR(26) NOT NULL,
    token_id VARCHAR(128) NOT NULL,
    expires_at BIGINT NOT NULL,
    PRIMARY KEY (issuer_id, token_id)
);
CREATE INDEX IF NOT EXISTS idx_wi_replay_jti_expires_at ON wi_replay_jti(expires_at);

INSERT INTO wi_policies (
    id, name, description, position, mode, built_in,
    applies_to, allowed_method_types, allowed_issuer_ids, allowed_cidrs,
    static_rules, token_rules, owner_rules, allowed_target_kinds,
    created_by, created_at, updated_at
) VALUES (
    'default-workload-policy',
    'Default',
    'Built-in fallback policy. Always evaluated last and allows existing methods.',
    1000000,
    'enforce',
    TRUE,
    '{"all": true}'::jsonb,
    '["oidc_federation", "static_token"]'::jsonb,
    '[]'::jsonb,
    '[]'::jsonb,
    '{"expiry_required": false}'::jsonb,
    '{"default_lifetime_secs": 900, "max_lifetime_secs": 3600, "max_concurrent_tokens": 0, "exchange_required": false, "require_single_use_webhook_tokens": false}'::jsonb,
    '{"min_owners": 2, "grace_period_days": 14}'::jsonb,
    '["incoming_webhook", "bot_login", "plugin_trigger"]'::jsonb,
    'system',
    0,
    0
) ON CONFLICT (id) DO NOTHING;
