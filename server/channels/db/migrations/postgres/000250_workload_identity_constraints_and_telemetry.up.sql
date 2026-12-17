CREATE UNIQUE INDEX IF NOT EXISTS idx_wi_target_bindings_unique_webhook
    ON wi_target_bindings (kind, target_ref)
    WHERE kind = 'incoming_webhook' AND target_ref <> '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_wi_auth_methods_client_id
    ON wi_auth_methods ((config->>'client_id'))
    WHERE type = 'client_credentials' AND config->>'client_id' IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_wi_issued_tokens_expires
    ON wi_issued_tokens (expires_at);

CREATE INDEX IF NOT EXISTS idx_wi_activity_report_only
    ON wi_activity_events (report_only_result, timestamp DESC)
    WHERE report_only_result <> '';

ALTER TABLE wi_identities ADD COLUMN IF NOT EXISTS tokens_revoked_before BIGINT NOT NULL DEFAULT 0;

ALTER TABLE wi_target_bindings ADD COLUMN IF NOT EXISTS legacy_last_used_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE wi_target_bindings ADD COLUMN IF NOT EXISTS federated_last_used_at BIGINT NOT NULL DEFAULT 0;

UPDATE wi_policies
SET
    owner_rules = '{"min_owners": 1, "grace_period_days": 14}'::jsonb,
    allowed_method_types = '["oidc_federation", "client_credentials", "static_token", "webhook_secret"]'::jsonb
WHERE id = 'default-workload-policy' AND updated_at = 0;
