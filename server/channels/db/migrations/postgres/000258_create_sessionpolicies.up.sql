-- Session policies, the built-in Default and Single sign-on policies
-- included. A NULL limit is not set: the Single sign-on policy sets only its
-- own length and MaxConcurrentSessions NULL means no limit.
CREATE TABLE IF NOT EXISTS SessionPolicies (
	Id varchar(26) PRIMARY KEY,
	Name varchar(64) NOT NULL,
	BuiltIn varchar(32) NOT NULL DEFAULT '',
	MaxLengthWebHours bigint NULL,
	MaxLengthDesktopHours bigint NULL,
	MaxLengthMobileHours bigint NULL,
	IdleTimeoutMinutes bigint NULL,
	ExtendWithActivity boolean NULL,
	TerminateOnPasswordChange boolean NULL,
	MaxAgeHours bigint NULL,
	MaxConcurrentSessions integer NULL,
	WhenLimitReached varchar(32) NOT NULL DEFAULT '',
	AccessTokens varchar(32) NOT NULL DEFAULT '',
	CreateAt bigint NOT NULL,
	UpdateAt bigint NOT NULL
);
