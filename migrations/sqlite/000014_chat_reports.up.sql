ALTER TABLE messages ADD COLUMN report_snapshot TEXT;
ALTER TABLE messages ADD COLUMN report_checked BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE IF NOT EXISTS reports (
 id TEXT PRIMARY KEY,
 tenant_id INTEGER NOT NULL,
 owner_user_id TEXT NOT NULL,
 session_id TEXT NOT NULL,
 message_id TEXT NOT NULL,
 latest_revision INTEGER NOT NULL CHECK (latest_revision > 0),
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 CONSTRAINT uq_report_message UNIQUE (tenant_id,message_id)
);
CREATE INDEX IF NOT EXISTS idx_reports_owner ON reports(tenant_id,owner_user_id,updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_reports_session ON reports(session_id);
CREATE TABLE IF NOT EXISTS report_versions (
 report_id TEXT NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
 revision INTEGER NOT NULL CHECK (revision > 0),
 title TEXT NOT NULL,
 body_markdown TEXT NOT NULL,
 body_hash TEXT NOT NULL,
 template_id TEXT NOT NULL DEFAULT '',
 editor_user_id TEXT NOT NULL,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY (report_id,revision)
);
