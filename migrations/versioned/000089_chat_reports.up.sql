ALTER TABLE messages ADD COLUMN IF NOT EXISTS report_snapshot JSONB;
ALTER TABLE messages ADD COLUMN IF NOT EXISTS report_checked BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE IF NOT EXISTS reports (
 id VARCHAR(36) PRIMARY KEY,
 tenant_id BIGINT NOT NULL,
 owner_user_id VARCHAR(512) NOT NULL,
 session_id VARCHAR(36) NOT NULL,
 message_id VARCHAR(36) NOT NULL,
 latest_revision INTEGER NOT NULL CHECK (latest_revision > 0),
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 CONSTRAINT uq_report_message UNIQUE (tenant_id, message_id)
);
CREATE INDEX IF NOT EXISTS idx_reports_owner ON reports(tenant_id,owner_user_id,updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_reports_session ON reports(session_id);
CREATE TABLE IF NOT EXISTS report_versions (
 report_id VARCHAR(36) NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
 revision INTEGER NOT NULL CHECK (revision > 0),
 title TEXT NOT NULL,
 body_markdown TEXT NOT NULL,
 body_hash VARCHAR(64) NOT NULL,
 template_id TEXT NOT NULL DEFAULT '',
 editor_user_id VARCHAR(512) NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY (report_id,revision)
);
