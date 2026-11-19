package enterpriseaccess

import (
	"context"
	"database/sql"
	"os"
)

// Enabled is explicit opt-in. Keep the old flag for existing isolated deployments.
func Enabled() bool {
	return os.Getenv("ZHISHU_ENTERPRISE_ENABLED") == "true" || os.Getenv("WEKNORA_ENTERPRISE_ACCESS_LAB") == "true"
}

// InitializeDirectory imports identities without assigning any management role.
// Existing directory overrides, organizations and resource ownership are preserved.
func InitializeDirectory(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	name := os.Getenv("ZHISHU_ENTERPRISE_NAME")
	if name == "" {
		name = "本企业"
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO enterprise_profile(id,name) VALUES(1,$1) ON CONFLICT(id) DO NOTHING`, name); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO enterprise_people(user_id,active,guest)
 SELECT id,is_active,FALSE FROM users WHERE deleted_at IS NULL
 ON CONFLICT(user_id) DO NOTHING`); err != nil {
		return err
	}
	return tx.Commit()
}
