package repository

import (
	"context"
	"errors"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
)

func (r *userRepository) AccountDeletionPreview(ctx context.Context, userID string) (*types.AccountDeletionPreview, error) {
	db := r.db.WithContext(ctx)
	var user types.User
	if err := db.Select("id", "username", "tenant_id", "created_at").First(&user, "id = ?", userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	preview := &types.AccountDeletionPreview{
		PersonalWorkspaces: []types.AccountDeletionWorkspace{},
		KnowledgeBases:     []types.AccountDeletionKnowledgeBase{},
	}
	member := db.Model(&types.TenantMember{}).Select("1").
		Where("tenant_id = tenants.id AND user_id = ? AND role = ? AND status = ?", userID, "owner", "active")
	legacyNames := []string{user.Username, types.DefaultPersonalWorkspaceName(user.Username), user.Username + "'s Workspace"}
	if err := db.Model(&types.Tenant{}).Select("id", "name").
		Where(`personal_workspace_owner_id = ? OR (personal_workspace_owner_id = '' AND id = ?
			AND name IN ? AND description = ? AND created_at BETWEEN ? AND ? AND EXISTS (?))`,
			userID, user.TenantID, legacyNames, types.DefaultPersonalWorkspaceDescription,
			user.CreatedAt.Add(-time.Minute), user.CreatedAt, member).
		Order("id").Scan(&preview.PersonalWorkspaces).Error; err != nil {
		return nil, err
	}
	workspaceIDs := make([]uint64, 0, len(preview.PersonalWorkspaces))
	for _, workspace := range preview.PersonalWorkspaces {
		workspaceIDs = append(workspaceIDs, workspace.ID)
	}
	ownedKBs := db.Model(&types.KnowledgeBase{}).
		Where(db.Where("creator_id = ?", userID).Or("tenant_id IN ?", workspaceIDs))
	documents := db.Model(&types.Knowledge{}).Select("count(*)").
		Where("tenant_id = knowledge_bases.tenant_id AND knowledge_base_id = knowledge_bases.id")
	if err := ownedKBs.Session(&gorm.Session{}).
		Select("id, name, tenant_id, (?) AS documents", documents).
		Order("tenant_id, id").Scan(&preview.KnowledgeBases).Error; err != nil {
		return nil, err
	}
	attribution := db.Model(&types.AuditLog{}).Select("1").
		Where("tenant_id = knowledges.tenant_id AND target_id = knowledges.id").
		Where("actor_user_id = ? AND action = ? AND target_type = ?", userID, types.AuditActionKnowledgeCreated, "knowledge")
	if err := db.Model(&types.Knowledge{}).
		Where("EXISTS (?)", attribution).
		Where("knowledge_base_id NOT IN (?)", ownedKBs.Select("id")).
		Count(&preview.OtherDocuments).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&types.CustomAgent{}).
		Where(db.Where("created_by = ?", userID).Or("tenant_id IN ?", workspaceIDs)).
		Count(&preview.CustomAgents).Error; err != nil {
		return nil, err
	}
	return preview, nil
}
