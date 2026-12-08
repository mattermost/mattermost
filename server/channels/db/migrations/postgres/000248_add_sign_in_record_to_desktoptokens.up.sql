-- The sign-in record of a single sign-on that ran in the system browser,
-- carried to the session the desktop app creates from the token.
ALTER TABLE DesktopTokens ADD COLUMN IF NOT EXISTS IdentityId varchar(26) NULL;
ALTER TABLE DesktopTokens ADD COLUMN IF NOT EXISTS ProviderId varchar(32) NULL;
ALTER TABLE DesktopTokens ADD COLUMN IF NOT EXISTS MfaMethod varchar(32) NULL;
ALTER TABLE DesktopTokens ADD COLUMN IF NOT EXISTS SignedInAt bigint NULL;
ALTER TABLE DesktopTokens ADD COLUMN IF NOT EXISTS CredentialType varchar(32) NULL;
ALTER TABLE DesktopTokens ADD COLUMN IF NOT EXISTS IdTokenCheck varchar(32) NULL;
ALTER TABLE DesktopTokens ADD COLUMN IF NOT EXISTS ProviderSessionId varchar(512) NULL;
