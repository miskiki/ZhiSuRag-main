CREATE TABLE enterprise_profile (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    name VARCHAR(255) NOT NULL,
    revision BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE enterprise_people (
    user_id VARCHAR(36) PRIMARY KEY REFERENCES users(id),
    active BOOLEAN NOT NULL DEFAULT FALSE,
    guest BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE TABLE enterprise_departments (
    id VARCHAR(36) PRIMARY KEY,
    parent_id VARCHAR(36) REFERENCES enterprise_departments(id),
    name VARCHAR(255) NOT NULL,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE TABLE enterprise_department_people (
    department_id VARCHAR(36) NOT NULL REFERENCES enterprise_departments(id),
    user_id VARCHAR(36) NOT NULL REFERENCES enterprise_people(user_id),
    primary_department BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (department_id, user_id)
);

CREATE INDEX enterprise_department_people_user ON enterprise_department_people (user_id);
CREATE UNIQUE INDEX enterprise_department_people_primary
    ON enterprise_department_people (user_id) WHERE primary_department;

CREATE TABLE enterprise_projects (
    id VARCHAR(36) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    active BOOLEAN NOT NULL DEFAULT TRUE,
    starts_at BIGINT NOT NULL,
    expires_at BIGINT,
    CHECK (expires_at IS NULL OR expires_at > starts_at)
);

CREATE TABLE enterprise_project_people (
    project_id VARCHAR(36) NOT NULL REFERENCES enterprise_projects(id),
    user_id VARCHAR(36) NOT NULL REFERENCES enterprise_people(user_id),
    expires_at BIGINT,
    PRIMARY KEY (project_id, user_id)
);

CREATE INDEX enterprise_project_people_user ON enterprise_project_people (user_id);

-- All effective-time fields are Unix seconds. Each row grants one operation.
CREATE TABLE enterprise_workspace_grants (
    id VARCHAR(36) PRIMARY KEY,
    workspace_id INTEGER NOT NULL REFERENCES tenants(id),
    user_id VARCHAR(36) REFERENCES enterprise_people(user_id),
    department_id VARCHAR(36) REFERENCES enterprise_departments(id),
    project_id VARCHAR(36) REFERENCES enterprise_projects(id),
    all_employees BOOLEAN NOT NULL DEFAULT FALSE,
    include_subdepartments BOOLEAN NOT NULL DEFAULT FALSE,
    action VARCHAR(64) NOT NULL,
    granted_by VARCHAR(36) NOT NULL REFERENCES users(id),
    starts_at BIGINT NOT NULL,
    expires_at BIGINT,
    revoked_at BIGINT,
    CHECK (expires_at IS NULL OR expires_at > starts_at),
    CHECK (NOT include_subdepartments OR department_id IS NOT NULL),
    CHECK (
        (CASE WHEN user_id IS NULL THEN 0 ELSE 1 END)
        + (CASE WHEN department_id IS NULL THEN 0 ELSE 1 END)
        + (CASE WHEN project_id IS NULL THEN 0 ELSE 1 END)
        + (CASE WHEN all_employees THEN 1 ELSE 0 END) = 1
    )
);

CREATE INDEX enterprise_workspace_grants_lookup
    ON enterprise_workspace_grants (workspace_id, action) WHERE revoked_at IS NULL;

CREATE TABLE enterprise_access_audit (
    revision BIGINT PRIMARY KEY,
    actor_id VARCHAR(36) NOT NULL REFERENCES users(id),
    operation VARCHAR(32) NOT NULL,
    details TEXT NOT NULL,
    occurred_at BIGINT NOT NULL
);
