-- morph:nontransactional
-- Issuing a new link removes the account's unredeemed ones.
-- CONCURRENTLY cannot run inside a transaction, so this must be the only
-- statement in the file.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_emergencysetuplinks_userid ON EmergencySetupLinks (UserId);
