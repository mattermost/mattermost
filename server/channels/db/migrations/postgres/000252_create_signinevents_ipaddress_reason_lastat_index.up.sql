-- morph:nontransactional
-- Finding the row a repeated refusal from one address is counted in.
-- CONCURRENTLY cannot run inside a transaction, so this must be the only
-- statement in the file.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_signinevents_ipaddress_reason_lastat ON SignInEvents (IpAddress, Reason, LastAt);
