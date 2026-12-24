-- morph:nontransactional
-- Listing by time and the retention job's deletes.
-- CONCURRENTLY cannot run inside a transaction, so this must be the only
-- statement in the file.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_signinevents_createat ON SignInEvents (CreateAt);
