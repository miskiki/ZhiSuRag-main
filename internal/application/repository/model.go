package repository

import (
	"context"
	"errors"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
)

// modelRepository implements the model repository interface
type modelRepository struct {
	db *gorm.DB
}

// NewModelRepository creates a new model repository
func NewModelRepository(db *gorm.DB) interfaces.ModelRepository {
	return &modelRepository{db: db}
}

// Create creates a new model
func (r *modelRepository) Create(ctx context.Context, m *types.Model) error {
	return r.writeModel(ctx, m, func(db *gorm.DB) error { return db.Create(m).Error })
}

// GetByID retrieves a model by ID
func (r *modelRepository) GetByID(ctx context.Context, tenantID uint64, id string) (*types.Model, error) {
	var m types.Model
	if err := r.db.WithContext(ctx).Where("id = ?", id).Where(
		"(tenant_id = ? OR is_builtin = true)", tenantID,
	).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// List lists models with optional filtering
func (r *modelRepository) List(
	ctx context.Context, tenantID uint64, modelType types.ModelType, source types.ModelSource,
) ([]*types.Model, error) {
	var models []*types.Model
	query := r.db.WithContext(ctx).Where(
		"(tenant_id = ? OR is_builtin = true)", tenantID,
	)

	if modelType != "" {
		query = query.Where("type = ?", modelType)
	}

	if source != "" {
		query = query.Where("source = ?", source)
	}

	if err := query.Find(&models).Error; err != nil {
		return nil, err
	}

	return models, nil
}

// Update updates a model
func (r *modelRepository) Update(ctx context.Context, m *types.Model) error {
	return r.writeModel(ctx, m, func(db *gorm.DB) error {
		result := db.Model(&types.Model{}).Where("id = ? AND tenant_id = ?", m.ID, m.TenantID).
			Select("*").Updates(m)
		if result.Error == nil && result.RowsAffected == 0 &&
			m.IsBuiltin && m.IsDefault && types.IsPlatformDefaultModelType(m.Type) {
			return gorm.ErrRecordNotFound
		}
		return result.Error
	})
}

func (r *modelRepository) writeModel(ctx context.Context, m *types.Model, save func(*gorm.DB) error) error {
	db := r.db.WithContext(ctx)
	if !m.IsBuiltin || !m.IsDefault || !types.IsPlatformDefaultModelType(m.Type) {
		return save(db)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// SQLite serializes writes through its writer lock. PostgreSQL needs
		// a per-type lock even when no default row existed before this write.
		if tx.Dialector.Name() == "postgres" {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?), hashtext(?))", "platform_model_default", m.Type).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&types.Model{}).
			Where("is_builtin = ? AND is_default = ? AND type = ? AND id <> ?", true, true, m.Type, m.ID).
			UpdateColumn("is_default", false).Error; err != nil {
			return err
		}
		return save(tx)
	})
}

// Delete deletes a model
func (r *modelRepository) Delete(ctx context.Context, tenantID uint64, id string) error {
	return r.db.WithContext(ctx).Where(
		"id = ? AND tenant_id = ?", id, tenantID,
	).Delete(&types.Model{}).Error
}

// CountReferences counts knowledge bases and custom agents outside
// excludeTenantID that bind this model. Used before un-sharing a builtin
// model: other workspaces may rely on it, so flipping is_builtin off would
// break their runtime.
func (r *modelRepository) CountReferences(
	ctx context.Context, modelID string, excludeTenantID uint64,
) (int64, int64, error) {
	var kbCount int64
	if err := scopeKnowledgeBasesByModelID(
		r.db.WithContext(ctx).Model(&types.KnowledgeBase{}).
			Where("tenant_id != ?", excludeTenantID),
		modelID,
	).Count(&kbCount).Error; err != nil {
		return 0, 0, err
	}

	var agentCount int64
	if err := scopeCustomAgentsByModelID(
		r.db.WithContext(ctx).Model(&types.CustomAgent{}).
			Where("tenant_id != ?", excludeTenantID),
		modelID,
	).Count(&agentCount).Error; err != nil {
		return 0, 0, err
	}

	return kbCount, agentCount, nil
}

// ClearDefaultByType clears the default flag for all models of a specific type
// This is a batch operation that updates all matching records in one query
func (r *modelRepository) ClearDefaultByType(
	ctx context.Context,
	tenantID uint,
	modelType types.ModelType,
	excludeID string,
) error {
	query := r.db.WithContext(ctx).Model(&types.Model{}).Where(
		"tenant_id = ? AND type = ? AND is_default = ?", tenantID, modelType, true,
	)
	if types.IsPlatformDefaultModelType(modelType) {
		query = query.Where("is_builtin = ?", false)
	}

	// If excludeID is provided, exclude that model from the update
	if excludeID != "" {
		query = query.Where("id != ?", excludeID)
	}

	// Batch update: set is_default to false for all matching records
	return query.Update("is_default", false).Error
}
