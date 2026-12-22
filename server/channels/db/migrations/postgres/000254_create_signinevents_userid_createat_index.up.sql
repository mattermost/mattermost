-- morph:nontransactional
-- A person's rows, on their page and at permanent deletion.
-- CONCURRENTLY cannot run inside a transaction, so this must be the only
-- statement in the file.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_signinevents_userid_createat ON SignInEvents (UserId, CreateAt);
