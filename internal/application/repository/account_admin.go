package repository

import (
	"context"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *userRepository) SetAccountAdmin(ctx context.Context, id string, enabled bool) error {
	result := r.db.WithContext(ctx).Model(&types.User{}).
		Where("id = ? AND is_system_admin = ?", id, false).
		Update("is_account_admin", enabled)
	if result.Error == nil && result.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return result.Error
}

func (r *userRepository) RecordAccountActivity(ctx context.Context, id string, now time.Time) error {
	return r.db.WithContext(ctx).Model(&types.User{}).
		Where("id = ? AND is_active = ?", id, true).
		Where("last_account_activity_at IS NULL OR last_account_activity_at < ?", now.Add(-time.Minute)).
		UpdateColumn("last_account_activity_at", now).Error
}

func (r *userRepository) AccountOverview(ctx context.Context, since time.Time) (types.AccountOverview, error) {
	var overview types.AccountOverview
	err := r.db.WithContext(ctx).Model(&types.User{}).Select(
		"COUNT(*) AS total, COUNT(CASE WHEN is_active = ? THEN 1 END) AS enabled, COUNT(CASE WHEN is_active = ? AND last_account_activity_at >= ? THEN 1 END) AS recently_active",
		true, true, since,
	).Scan(&overview).Error
	return overview, err
}

func (r *userRepository) ResetDelegatedAccountPassword(ctx context.Context, id, hash string, enterprise bool) (bool, error) {
	var changed bool
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var account types.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "preferences").Where("id = ?", id).First(&account).Error; err != nil {
			return err
		}
		if account.Preferences.OidcOnlyLogin != nil && *account.Preferences.OidcOnlyLogin {
			return nil
		}
		query := tx.Model(&types.User{}).
			Where("id = ? AND is_system_admin = ? AND is_account_admin = ? AND can_access_all_tenants = ?", id, false, false, false).
			Where(`NOT EXISTS (SELECT 1 FROM tenant_members AS m WHERE m.user_id = users.id
				AND m.deleted_at IS NULL AND m.status = 'active'
				AND (m.role = 'admin' OR (m.role = 'owner' AND (users.tenant_id IS NULL OR m.tenant_id <> users.tenant_id))))`)
		if enterprise {
			query = query.Where(`NOT EXISTS (SELECT 1 FROM enterprise_executives WHERE user_id = users.id)
				AND NOT EXISTS (SELECT 1 FROM enterprise_department_people WHERE user_id = users.id AND is_lead = ?)
				AND NOT EXISTS (SELECT 1 FROM enterprise_project_people WHERE user_id = users.id AND is_lead = ?)`, true, true)
		}
		result := query.Updates(map[string]any{
			"password_hash":            hash,
			"last_account_activity_at": nil,
		})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		changed = true
		return tx.Model(&types.AuthToken{}).Where("user_id = ?", id).Update("is_revoked", true).Error
	})
	return changed, err
}
