-- One row per sign-in, refusal or emergency access event. UserId is empty for
-- a sign-in name that matches no account; the name itself is never stored.
-- Repeated refusals from one address for one reason share a row, counted in
-- Count, with LastAt the latest of them.
CREATE TABLE IF NOT EXISTS SignInEvents (
	Id varchar(26) PRIMARY KEY,
	CreateAt bigint NOT NULL,
	LastAt bigint NOT NULL,
	Count integer NOT NULL DEFAULT 1,
	EventType varchar(32) NOT NULL,
	Result varchar(32) NOT NULL,
	Reason varchar(64) NOT NULL DEFAULT '',
	UserId varchar(26) NOT NULL DEFAULT '',
	SessionId varchar(26) NOT NULL DEFAULT '',
	ProviderId varchar(32) NOT NULL DEFAULT '',
	MfaMethod varchar(32) NOT NULL DEFAULT '',
	CredentialType varchar(32) NOT NULL DEFAULT '',
	IdTokenCheck varchar(32) NOT NULL DEFAULT '',
	ClientType varchar(32) NOT NULL DEFAULT '',
	UserAgent varchar(256) NOT NULL DEFAULT '',
	IpAddress varchar(64) NOT NULL DEFAULT '',
	PolicyId varchar(26) NOT NULL DEFAULT '',
	ReportOnly jsonb NULL
);
