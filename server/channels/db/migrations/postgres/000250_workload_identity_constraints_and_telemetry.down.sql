ALTER TABLE wi_target_bindings DROP COLUMN IF EXISTS federated_last_used_at;
ALTER TABLE wi_target_bindings DROP COLUMN IF EXISTS legacy_last_used_at;
DROP INDEX IF EXISTS idx_wi_target_bindings_unique_webhook;
