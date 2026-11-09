DROP TABLE IF EXISTS report_versions;
DROP TABLE IF EXISTS reports;
ALTER TABLE messages DROP COLUMN report_snapshot;
ALTER TABLE messages DROP COLUMN report_checked;
