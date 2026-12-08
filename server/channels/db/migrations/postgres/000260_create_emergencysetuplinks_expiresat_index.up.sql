-- morph:nontransactional
-- The cleanup of expired rows.
-- CONCURRENTLY cannot run inside a transaction, so this must be the only
-- statement in the file.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_emergencysetuplinks_expiresat ON EmergencySetupLinks (ExpiresAt);
