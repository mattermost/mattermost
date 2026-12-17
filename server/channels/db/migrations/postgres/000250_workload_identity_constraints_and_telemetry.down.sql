ALTER TABLE wi_target_bindings DROP COLUMN IF EXISTS federated_last_used_at;
ALTER TABLE wi_target_bindings DROP COLUMN IF EXISTS legacy_last_used_at;
DROP INDEX IF EXISTS idx_wi_target_bindings_unique_webhook;
DROP INDEX IF EXISTS idx_wi_auth_methods_client_id;
DROP INDEX IF EXISTS idx_wi_issued_tokens_expires;
DROP INDEX IF EXISTS idx_wi_activity_report_only;
