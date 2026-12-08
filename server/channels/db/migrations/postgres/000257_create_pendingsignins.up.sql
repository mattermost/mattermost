-- Sign-ins that passed their first step and still owe a second step or a
-- set-up. Id and Binding are SHA-256 digests; the raw token is never stored.
-- A row is consumed once and is never a session.
CREATE TABLE IF NOT EXISTS PendingSignIns (
	Id varchar(64) PRIMARY KEY,
	UserId varchar(26) NOT NULL,
	SignInRecord jsonb NOT NULL,
	Binding varchar(64) NOT NULL DEFAULT '',
	Purpose varchar(32) NOT NULL,
	Resume jsonb NOT NULL DEFAULT '{}',
	CreateAt bigint NOT NULL,
	ExpiresAt bigint NOT NULL,
	Attempts integer NOT NULL DEFAULT 0
);
