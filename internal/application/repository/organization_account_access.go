package repository

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

// organizationsForCaller is used by shared-space and resource discovery.
// Personal memberships belong to the authenticated web account and the
// workspace where it joined. Service principals retain tenant-only access.
func organizationsForCaller(ctx context.Context, db *gorm.DB, tenantID uint64) *gorm.DB {
	legacy := db.Session(&gorm.Session{NewDB: true}).Table("organization_tenant_members").
		Select("organization_id").Where("tenant_id = ?", tenantID)
	principal, ok := types.PrincipalFromContext(ctx)
	if !ok || principal.Type != types.PrincipalWebUser {
		return legacy
	}
	return db.Session(&gorm.Session{NewDB: true}).Raw(`
		SELECT organization_id FROM organization_tenant_members WHERE tenant_id = ?
		UNION
		SELECT organization_id FROM organization_account_members WHERE tenant_id = ? AND user_id = ?
	`, tenantID, tenantID, principal.ID)
}

// organizationAccountMember resolves an explicit account membership. The
// legacy role remains a separate fallback when the account has no grant.
func organizationAccountMember(ctx context.Context, db *gorm.DB, orgID string, tenantID uint64) (*types.OrganizationTenantMember, error) {
	principal, ok := types.PrincipalFromContext(ctx)
	if !ok || principal.Type != types.PrincipalWebUser {
		return nil, nil
	}
	var member types.OrganizationTenantMember
	tx := db.Table("organization_account_members").
		Select("organization_id, tenant_id, user_id AS representative_user_id, role").
		Where("organization_id = ? AND tenant_id = ? AND user_id = ?", orgID, tenantID, principal.ID).
		Limit(1).Find(&member)
	if tx.Error != nil || tx.RowsAffected == 0 {
		return nil, tx.Error
	}
	return &member, nil
}
