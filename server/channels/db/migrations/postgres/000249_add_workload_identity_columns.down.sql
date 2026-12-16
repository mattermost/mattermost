ALTER TABLE useraccesstokens DROP COLUMN IF EXISTS workloadidentityid;
ALTER TABLE useraccesstokens DROP COLUMN IF EXISTS createat;
ALTER TABLE incomingwebhooks DROP COLUMN IF EXISTS useworkloadidentity;
ALTER TABLE bots DROP COLUMN IF EXISTS useworkloadidentity;
