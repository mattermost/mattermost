-- One row per sign-in provider, built-in ones included. Name and ButtonColor
-- have no limit here because they are copied from config, which has none.
-- ProtectedSecrets maps a setting name to its encrypted value.
CREATE TABLE IF NOT EXISTS AuthProviders (
	Id varchar(32) PRIMARY KEY,
	Type varchar(32) NOT NULL,
	Name text NOT NULL DEFAULT '',
	Enabled boolean NOT NULL DEFAULT false,
	BuiltIn boolean NOT NULL DEFAULT false,
	EmailDomains jsonb NOT NULL DEFAULT '[]',
	MfaMapping jsonb NOT NULL DEFAULT '{}',
	Settings jsonb NOT NULL DEFAULT '{}',
	ProtectedSecrets jsonb NOT NULL DEFAULT '{}',
	UsedBy varchar(32) NOT NULL DEFAULT 'users',
	OnSignInPage boolean NOT NULL DEFAULT true,
	DisplayOrder integer NOT NULL DEFAULT 0,
	ButtonColor text NOT NULL DEFAULT '',
	CreateAccounts boolean NOT NULL DEFAULT true,
	SessionPolicyId varchar(26) NOT NULL DEFAULT '',
	CreateAt bigint NOT NULL,
	UpdateAt bigint NOT NULL
);
