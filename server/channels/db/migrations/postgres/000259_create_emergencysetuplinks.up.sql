-- One-time links a system admin issues for an account named in the Emergency
-- access policy. Id and ConfirmDigest are SHA-256 digests; the link itself is
-- never stored. UsedAt is set when the link is redeemed, once.
CREATE TABLE IF NOT EXISTS EmergencySetupLinks (
	Id varchar(64) PRIMARY KEY,
	UserId varchar(26) NOT NULL,
	IssuedBy varchar(26) NOT NULL,
	CreateAt bigint NOT NULL,
	ExpiresAt bigint NOT NULL,
	UsedAt bigint NOT NULL DEFAULT 0,
	ConfirmDigest varchar(64) NOT NULL DEFAULT '',
	ConfirmExpiresAt bigint NOT NULL DEFAULT 0
);
