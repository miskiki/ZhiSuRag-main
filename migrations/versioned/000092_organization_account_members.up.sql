ALTER TABLE organizations ADD COLUMN account_scoped BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE organization_account_members (
    organization_id VARCHAR(36) NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id VARCHAR(36) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id INTEGER NOT NULL,
    role VARCHAR(32) NOT NULL CHECK (role IN ('admin', 'editor', 'viewer')),
    PRIMARY KEY (organization_id, user_id, tenant_id)
);
CREATE INDEX idx_org_account_members_lookup ON organization_account_members(user_id, tenant_id);

CREATE TABLE organization_account_requests (
    organization_id VARCHAR(36) NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id VARCHAR(36) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id INTEGER NOT NULL,
    message TEXT NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL CHECK (status IN ('pending', 'approved', 'rejected')),
    PRIMARY KEY (organization_id, user_id, tenant_id)
);
