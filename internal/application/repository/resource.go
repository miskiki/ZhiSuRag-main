package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type resourceRepository struct{ db *gorm.DB }

// NewResourceRepository creates the persistence adapter for resource metadata.
func NewResourceRepository(db *gorm.DB) interfaces.ResourceRepository {
	return &resourceRepository{db: db}
}

func (r *resourceRepository) Create(ctx context.Context, resource *types.StoredResource) error {
	return r.db.WithContext(ctx).Create(resource).Error
}

func (r *resourceRepository) GetByID(ctx context.Context, id string) (*types.StoredResource, error) {
	var resource types.StoredResource
	err := r.db.WithContext(ctx).Where("id = ? AND state = ?", id, types.ResourceStateActive).First(&resource).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &resource, err
}

func (r *resourceRepository) GetByHandle(ctx context.Context, handle string) (*types.StoredResource, error) {
	var resource types.StoredResource
	err := r.db.WithContext(ctx).
		Where("handle = ? AND state = ?", handle, types.ResourceStateActive).
		First(&resource).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &resource, err
}

func (r *resourceRepository) GetByTenantLocation(
	ctx context.Context,
	tenantID uint64,
	locationHash string,
) (*types.StoredResource, error) {
	var resource types.StoredResource
	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND location_hash = ? AND state = ?",
			tenantID,
			locationHash,
			types.ResourceStateActive,
		).
		First(&resource).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &resource, err
}

func (r *resourceRepository) MarkDeleted(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Model(&types.StoredResource{}).Where("id = ?", id).
		Updates(map[string]interface{}{"state": types.ResourceStateDeleted, "deleted_at": time.Now()}).Error
}

func (r *resourceRepository) CreateBinding(ctx context.Context, binding *types.ResourceBinding) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(binding).Error
}

// HasKnowledgeBaseImage verifies the parser's stored image reference against
// a live document in the requested knowledge base (or the current workspace
// when the legacy proxy has no KB ID). LIKE only narrows candidates;
// the decoded URL must match exactly.
func (r *resourceRepository) HasKnowledgeBaseImage(ctx context.Context, tenantID uint64, knowledgeBaseID, reference string) (bool, error) {
	pattern := resourceJSONSearchPattern(reference)
	query := r.db.WithContext(ctx).Table("chunks AS image_chunk").
		Select("image_chunk.image_info").
		Joins("JOIN knowledges AS document ON document.id = image_chunk.knowledge_id AND document.tenant_id = image_chunk.tenant_id AND document.knowledge_base_id = image_chunk.knowledge_base_id").
		Where("image_chunk.tenant_id = ?", tenantID).
		Where("image_chunk.deleted_at IS NULL AND document.deleted_at IS NULL").
		Where("image_chunk.image_info LIKE ? ESCAPE '!'", pattern)
	if knowledgeBaseID != "" {
		query = query.Where("image_chunk.knowledge_base_id = ?", knowledgeBaseID)
	} else {
		query = query.Joins("JOIN knowledge_bases AS kb ON kb.id = document.knowledge_base_id AND kb.tenant_id = document.tenant_id AND kb.deleted_at IS NULL")
	}
	rows, err := query.Rows()
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return false, err
		}
		var images []types.ImageInfo
		if json.Unmarshal([]byte(raw), &images) != nil {
			continue
		}
		for _, image := range images {
			if image.URL == reference {
				return true, nil
			}
		}
	}
	return false, rows.Err()
}

// HasOwnedMessageFile checks structured file metadata only within live
// messages and sessions owned by this caller. SQL narrows the candidates.
func (r *resourceRepository) HasOwnedMessageFile(ctx context.Context, tenantID uint64, ownerID, reference string) (bool, error) {
	if ownerID == "" {
		return false, nil
	}
	pattern := resourceJSONSearchPattern(reference)
	rows, err := r.db.WithContext(ctx).Table("messages AS message").
		Select("message.images, message.artifacts, message.knowledge_references").
		Joins("JOIN sessions AS chat_session ON chat_session.id = message.session_id").
		Where("chat_session.tenant_id = ? AND chat_session.user_id = ?", tenantID, ownerID).
		Where("chat_session.deleted_at IS NULL AND message.deleted_at IS NULL").
		Where("(CAST(message.images AS TEXT) LIKE ? ESCAPE '!' OR CAST(message.artifacts AS TEXT) LIKE ? ESCAPE '!' OR CAST(message.knowledge_references AS TEXT) LIKE ? ESCAPE '!')", pattern, pattern, "%"+strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(reference)+"%").
		Rows()
	if err != nil {
		return false, err
	}
	defer rows.Close()

	referencedKBs := make(map[string]struct{})
	for rows.Next() {
		var images, artifacts, citations []byte
		if err := rows.Scan(&images, &artifacts, &citations); err != nil {
			return false, err
		}
		for _, raw := range [][]byte{images, artifacts} {
			var files []struct {
				URL string `json:"url"`
			}
			if json.Unmarshal(raw, &files) != nil {
				continue
			}
			for _, file := range files {
				if file.URL == reference {
					return true, nil
				}
			}
		}
		var refs types.References
		if json.Unmarshal(citations, &refs) == nil {
			for _, ref := range refs {
				if ref == nil || ref.KnowledgeBaseID == "" {
					continue
				}
				var images []types.ImageInfo
				if json.Unmarshal([]byte(ref.ImageInfo), &images) == nil {
					for _, image := range images {
						if image.URL == reference {
							referencedKBs[ref.KnowledgeBaseID] = struct{}{}
						}
					}
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	// Close before another query. SQLite can use one pooled connection.
	if err := rows.Close(); err != nil {
		return false, err
	}
	for kbID := range referencedKBs {
		ok, err := r.HasKnowledgeBaseImage(ctx, tenantID, kbID, reference)
		if ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

func resourceJSONSearchPattern(reference string) string {
	encoded, _ := json.Marshal(reference) // A string always encodes.
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(string(encoded)) + "%"
}

func (r *resourceRepository) CreateGrant(ctx context.Context, grant *types.ResourceAccessGrant) error {
	return r.db.WithContext(ctx).Create(grant).Error
}

func (r *resourceRepository) GetValidGrant(
	ctx context.Context,
	tokenHash string,
	now time.Time,
) (*types.ResourceAccessGrant, error) {
	var grant types.ResourceAccessGrant
	err := r.db.WithContext(ctx).
		Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", tokenHash, now).
		First(&grant).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &grant, err
}

// DeleteExpiredGrants drops grants that are past their expiry. A revoked grant
// is kept until then on purpose: it is the tombstone that stops a token derived
// for the same resource and window from re-creating the row and reviving access.
func (r *resourceRepository) DeleteExpiredGrants(ctx context.Context, before time.Time) error {
	return r.db.WithContext(ctx).
		Where("expires_at <= ?", before).
		Delete(&types.ResourceAccessGrant{}).Error
}
