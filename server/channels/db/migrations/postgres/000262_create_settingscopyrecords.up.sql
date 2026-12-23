-- One row per settings copy from config into the database. Id names the copy
-- (one per release increment), so a copy runs once across every node.
-- Fingerprints maps each copied key to a digest of the value copied, so a later
-- change of that key in config can be reported by name.
CREATE TABLE IF NOT EXISTS SettingsCopyRecords (
	Id varchar(32) PRIMARY KEY,
	CopiedKeys jsonb NOT NULL,
	Fingerprints jsonb NOT NULL,
	CreateAt bigint NOT NULL
);
