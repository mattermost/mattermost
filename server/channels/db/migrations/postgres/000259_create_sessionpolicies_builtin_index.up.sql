-- morph:nontransactional
-- One row per built-in policy, so seeding them is idempotent across nodes.
-- CONCURRENTLY cannot run inside a transaction, so this must be the only
-- statement in the file.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS idx_sessionpolicies_builtin ON SessionPolicies (BuiltIn) WHERE BuiltIn <> '';
