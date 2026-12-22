-- All nullable with no default: an older binary names its session columns
-- one by one and never sees these, and a session it creates leaves them NULL.
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS IdentityId varchar(26) NULL;
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS ProviderId varchar(32) NULL;
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS MfaMethod varchar(32) NULL;
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS SignedInAt bigint NULL;
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS CredentialType varchar(32) NULL;
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS IdTokenCheck varchar(32) NULL;
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS AuthPolicyId varchar(26) NULL;
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS SessionPolicyId varchar(26) NULL;
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS ProviderSessionId varchar(512) NULL;
ALTER TABLE Sessions ADD COLUMN IF NOT EXISTS ConfirmedAt bigint NULL;
