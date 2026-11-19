DROP TABLE IF EXISTS organization_account_requests;
DROP TABLE IF EXISTS organization_account_members;
ALTER TABLE organizations DROP COLUMN IF EXISTS account_scoped;
