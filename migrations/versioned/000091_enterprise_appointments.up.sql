CREATE TABLE enterprise_executives (
    user_id VARCHAR(36) PRIMARY KEY REFERENCES enterprise_people(user_id) ON DELETE CASCADE
);

ALTER TABLE enterprise_department_people ADD COLUMN is_lead BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE enterprise_project_people ADD COLUMN is_lead BOOLEAN NOT NULL DEFAULT FALSE;
