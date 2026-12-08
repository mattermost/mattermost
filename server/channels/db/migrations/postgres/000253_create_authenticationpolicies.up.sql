-- Ordered authentication policies. The built-in Default and Emergency access
-- policies are rows too, told apart by BuiltIn; list fields are JSON arrays.
-- Settings holds what a built-in policy keeps that has no column, such as the
-- Default policy's MFA page.
CREATE TABLE IF NOT EXISTS AuthenticationPolicies (
	Id varchar(26) PRIMARY KEY,
	Name varchar(64) NOT NULL,
	Position integer NOT NULL,
	Mode varchar(32) NOT NULL,
	BuiltIn varchar(32) NOT NULL DEFAULT '',
	Who text NOT NULL DEFAULT '',
	NamedAccountIds jsonb NOT NULL DEFAULT '[]',
	ExtraConditions jsonb NOT NULL DEFAULT '[]',
	MfaRequired boolean NOT NULL DEFAULT false,
	MfaMethods jsonb NOT NULL DEFAULT '[]',
	IfNoMethod varchar(32) NOT NULL DEFAULT '',
	AllowedProviderIds jsonb NOT NULL DEFAULT '[]',
	SessionPolicyId varchar(26) NOT NULL DEFAULT '',
	Settings jsonb NOT NULL DEFAULT '{}',
	CreateAt bigint NOT NULL,
	UpdateAt bigint NOT NULL
);
