package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrUserAlreadyExists  = errors.New("user already exists")
	ErrTokenNotFound      = errors.New("token not found")
	ErrCannotRevokeSelf   = errors.New("cannot revoke your own system admin privileges")
	ErrLastSystemAdmin    = errors.New("cannot revoke the last remaining system administrator")
	ErrUserNotSystemAdmin = errors.New("user is not a system administrator")
)

// userRepository implements user repository interface
type userRepository struct {
	db *gorm.DB
}

// NewUserRepository creates a new user repository
func NewUserRepository(db *gorm.DB) interfaces.UserRepository {
	return &userRepository{db: db}
}

// CreateUser creates a user
func (r *userRepository) CreateUser(ctx context.Context, user *types.User) error {
	// users.tenant_id is nullable in both PostgreSQL and SQLite. GORM would
	// otherwise serialise the uint64 zero value as 0, which violates the
	// PostgreSQL FK and loses the distinction between "not provisioned yet"
	// and a real tenant. Omitting the column stores SQL NULL; reads hydrate it
	// back as zero, the domain sentinel used by tenantless auth flows.
	create := func(db *gorm.DB) error {
		if user != nil && user.TenantID == 0 {
			db = db.Omit("tenant_id")
		}
		return db.Create(user).Error
	}
	db := r.db.WithContext(ctx)
	if !enterpriseaccess.Enabled() {
		return create(db)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := create(tx); err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO enterprise_people (user_id, active, guest)
SELECT id, TRUE, FALSE FROM users WHERE id = ? AND deleted_at IS NULL
ON CONFLICT (user_id) DO NOTHING`, user.ID).Error
	})
}

// GetUserByID gets a user by ID
func (r *userRepository) GetUserByID(ctx context.Context, id string) (*types.User, error) {
	var user types.User
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

// GetUsersByIDs batch-fetches users by id with a single SELECT … WHERE id IN (…)
// and projects the result into a map keyed by user id. Returns an empty
// map for an empty input slice. Missing ids are silently absent from
// the result (consistent with the interface contract used by tenant
// member hydration).
func (r *userRepository) GetUsersByIDs(ctx context.Context, ids []string) (map[string]*types.User, error) {
	out := make(map[string]*types.User, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var users []*types.User
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	for _, u := range users {
		out[u.ID] = u
	}
	return out, nil
}

// GetUserByEmail gets a user by email
func (r *userRepository) GetUserByEmail(ctx context.Context, email string) (*types.User, error) {
	var user types.User
	if err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

// GetUserByUsername gets a user by username
func (r *userRepository) GetUserByUsername(ctx context.Context, username string) (*types.User, error) {
	var user types.User
	if err := r.db.WithContext(ctx).Where("username = ?", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

// GetUserByTenantID gets the first user (owner) of a tenant
func (r *userRepository) GetUserByTenantID(ctx context.Context, tenantID uint64) (*types.User, error) {
	var user types.User
	if err := r.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Order("created_at ASC").First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

// UpdateUser updates a user
func (r *userRepository) UpdateUser(ctx context.Context, user *types.User) error {
	if user != nil && user.TenantID == 0 {
		return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// Preserve Save's all-fields behaviour while keeping the nullable
			// tenant column out of the struct write, then explicitly store NULL.
			// Writing uint64(0) would violate the PostgreSQL tenant FK.
			if err := tx.Omit("tenant_id", "is_account_admin", "last_account_activity_at").Save(user).Error; err != nil {
				return err
			}
			return tx.Model(&types.User{}).
				Where("id = ?", user.ID).
				UpdateColumn("tenant_id", nil).Error
		})
	}
	return r.db.WithContext(ctx).Omit("is_account_admin", "last_account_activity_at").Save(user).Error
}

// DeleteUser deletes a user
func (r *userRepository) DeleteUser(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&types.User{}).Error
}

// ListUsers lists users with pagination
func (r *userRepository) ListUsers(ctx context.Context, offset, limit int) ([]*types.User, error) {
	var users []*types.User
	query := r.db.WithContext(ctx).Order("created_at DESC")

	if limit > 0 {
		query = query.Limit(limit)
	}

	if offset > 0 {
		query = query.Offset(offset)
	}

	if err := query.Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// ListUsersPaged lists users with keyword search (username OR email,
// case-insensitive via LOWER() LIKE — the same dual-database-safe pattern
// as the tenant-member directory), tri-state is_active / is_system_admin
// filters, and offset/limit paging. Returns the page plus the total count
// matching the identical predicates so the UI can render pagination without
// a second roundtrip (mirrors ListSystemAdmins). Ordered created_at DESC,
// id ASC for deterministic paging across boundaries. limit <= 0 means
// "no limit".
func (r *userRepository) ListUsersPaged(
	ctx context.Context, search string, isActive, isSystemAdmin *bool, offset, limit int,
) ([]*types.User, int64, error) {
	var users []*types.User
	var total int64

	base := r.db.WithContext(ctx).Model(&types.User{})
	if s := strings.TrimSpace(search); s != "" {
		like := "%" + escapeLikePattern(s) + "%"
		base = base.Where(
			"(LOWER(username) LIKE LOWER(?) OR LOWER(email) LIKE LOWER(?))",
			like, like,
		)
	}
	if isActive != nil {
		base = base.Where("is_active = ?", *isActive)
	}
	if isSystemAdmin != nil {
		base = base.Where("is_system_admin = ?", *isSystemAdmin)
	}
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query := base.Order("created_at DESC, id ASC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}
	if err := query.Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

// ListSystemAdmins lists users where is_system_admin = true.
//
// Walks idx_users_is_system_admin (created in migration 000052), so the
// query stays cheap even on a large users table — only the small subset
// of system admins is scanned. Returns total count alongside the page so
// the management UI can render pagination without a second roundtrip.
//
// Ordered by created_at DESC for stable, newest-first listing; ties are
// further broken by id to keep paging deterministic across boundaries.
// limit <= 0 means "no limit" (matches ListUsers semantics); callers in
// production pass a sane page size.
func (r *userRepository) ListSystemAdmins(ctx context.Context, offset, limit int) ([]*types.User, int64, error) {
	var users []*types.User
	var total int64

	base := r.db.WithContext(ctx).Model(&types.User{}).Where("is_system_admin = ?", true)
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query := base.Order("created_at DESC, id ASC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if offset > 0 {
		query = query.Offset(offset)
	}
	if err := query.Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

// RevokeSystemAdmin revokes system-admin privileges inside a transaction.
// It locks the current admin rows before counting so concurrent revokes
// cannot both observe "two admins" and leave the platform with zero.
//
// Return contract:
//   - (user, nil): revoke actually happened; user.IsSystemAdmin == false
//   - (user, ErrUserNotSystemAdmin): target was already not an admin;
//     no row was written. Caller should treat as idempotent success but
//     MUST distinguish it from a real revoke for audit purposes — the
//     surfaced `user` is the unchanged DB row.
//   - (nil, ErrCannotRevokeSelf | ErrLastSystemAdmin | ErrUserNotFound | …):
//     hard rejection; no row written.
func (r *userRepository) RevokeSystemAdmin(ctx context.Context, userID, actorID string) (*types.User, error) {
	if userID == actorID {
		return nil, ErrCannotRevokeSelf
	}

	var revoked *types.User
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		locking := func(db *gorm.DB) *gorm.DB {
			switch tx.Dialector.Name() {
			case "postgres", "mysql":
				return db.Clauses(clause.Locking{Strength: "UPDATE"})
			default:
				return db
			}
		}
		var user types.User
		if err := locking(tx).
			Where("id = ?", userID).
			First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrUserNotFound
			}
			return err
		}
		if !user.IsSystemAdmin {
			revoked = &user
			return ErrUserNotSystemAdmin
		}

		var admins []types.User
		if err := locking(tx).
			Where("is_system_admin = ?", true).
			Find(&admins).Error; err != nil {
			return err
		}
		if len(admins) <= 1 {
			return ErrLastSystemAdmin
		}

		user.IsSystemAdmin = false
		if err := tx.Save(&user).Error; err != nil {
			return err
		}
		revoked = &user
		return nil
	})
	// Propagate ErrUserNotSystemAdmin up to the handler alongside the
	// (unchanged) user row. The handler treats it as idempotent success
	// but emits an audit row with changed=false so a probing pattern
	// ("revoke every random user id we know") still leaves a trail.
	if errors.Is(err, ErrUserNotSystemAdmin) {
		return revoked, err
	}
	if err != nil {
		return nil, err
	}
	return revoked, nil
}

// SearchUsers searches users by username or email
func (r *userRepository) SearchUsers(ctx context.Context, query string, limit int) ([]*types.User, error) {
	var users []*types.User
	searchPattern := "%" + query + "%"

	dbQuery := r.db.WithContext(ctx).
		Where("username ILIKE ? OR email ILIKE ?", searchPattern, searchPattern).
		Where("is_active = ?", true).
		Order("username ASC")

	if limit > 0 {
		dbQuery = dbQuery.Limit(limit)
	} else {
		dbQuery = dbQuery.Limit(20) // default limit
	}

	if err := dbQuery.Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

// authTokenRepository implements auth token repository interface
type authTokenRepository struct {
	db *gorm.DB
}

// NewAuthTokenRepository creates a new auth token repository
func NewAuthTokenRepository(db *gorm.DB) interfaces.AuthTokenRepository {
	return &authTokenRepository{db: db}
}

func (r *authTokenRepository) SaveTokenPair(ctx context.Context, access, refresh *types.AuthToken, previousRefreshID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if previousRefreshID != "" {
			result := tx.Model(&types.AuthToken{}).
				Where("id = ? AND user_id = ? AND token_type = ? AND is_revoked = ? AND expires_at > ?", previousRefreshID, refresh.UserID, "refresh_token", false, time.Now()).
				Update("is_revoked", true)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrTokenNotFound
			}
		}
		return tx.Create([]*types.AuthToken{access, refresh}).Error
	})
}

// GetTokenByValue gets a token by its value
func (r *authTokenRepository) GetTokenByValue(ctx context.Context, tokenValue string) (*types.AuthToken, error) {
	var token types.AuthToken
	if err := r.db.WithContext(ctx).Where("token = ?", tokenValue).First(&token).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTokenNotFound
		}
		return nil, err
	}
	return &token, nil
}

// GetTokensByUserID gets all tokens for a user
func (r *authTokenRepository) GetTokensByUserID(ctx context.Context, userID string) ([]*types.AuthToken, error) {
	var tokens []*types.AuthToken
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).Find(&tokens).Error; err != nil {
		return nil, err
	}
	return tokens, nil
}

// UpdateToken updates a token
func (r *authTokenRepository) UpdateToken(ctx context.Context, token *types.AuthToken) error {
	return r.db.WithContext(ctx).Save(token).Error
}

// DeleteToken deletes a token
func (r *authTokenRepository) DeleteToken(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&types.AuthToken{}).Error
}

// DeleteExpiredTokens deletes all expired tokens
func (r *authTokenRepository) DeleteExpiredTokens(ctx context.Context) error {
	return r.db.WithContext(ctx).Where("expires_at < NOW()").Delete(&types.AuthToken{}).Error
}

// RevokeTokensByUserID revokes all tokens for a user
func (r *authTokenRepository) RevokeTokensByUserID(ctx context.Context, userID string) error {
	return r.db.WithContext(ctx).Model(&types.AuthToken{}).Where("user_id = ?", userID).Update("is_revoked", true).Error
}

// RevokeBySessionID revokes every live token of one login session
// (v2.15 会话管理：面板踢除单条会话的实现；user_id 双重限定防止越权)。
func (r *authTokenRepository) RevokeBySessionID(ctx context.Context, userID, sessionID string) error {
	return r.db.WithContext(ctx).Model(&types.AuthToken{}).
		Where("user_id = ? AND session_id = ? AND is_revoked = ?", userID, sessionID, false).
		Update("is_revoked", true).Error
}

// GetLatestSessionToken returns the newest live token record of one login
// session. The session view projects one row per session from it
// (device_label / device_ip / created_at 均以最新令牌为准)。
func (r *authTokenRepository) GetLatestSessionToken(ctx context.Context, userID, sessionID string) (*types.AuthToken, error) {
	var record types.AuthToken
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND session_id = ? AND is_revoked = ? AND expires_at > NOW()", userID, sessionID, false).
		Order("created_at DESC").
		First(&record).Error
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// UpdateUsername changes the username and synchronizes an eligible personal workspace.
func (r *userRepository) UpdateUsername(ctx context.Context, id, username string) (*types.UsernameChange, error) {
	change := &types.UsernameChange{}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user types.User
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, "id = ?", id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		if err != nil {
			return err
		}
		change.User = &user
		if user.Username == username {
			return nil
		}
		oldUsername := user.Username
		oldName := types.DefaultPersonalWorkspaceName(oldUsername)
		legacyEnglishName := oldUsername + "'s Workspace"
		if err := tx.Model(&user).Update("username", username).Error; err != nil {
			return err
		}
		if user.TenantID == 0 {
			return nil
		}
		newName := types.DefaultPersonalWorkspaceName(username)
		// Legacy workspaces have no owner marker. Recognize the original
		// registration defaults only for an unshared space with an active owner.
		result := tx.Model(&types.Tenant{}).
			Where("id = ? AND name IN ?", user.TenantID, []string{oldName, oldUsername, legacyEnglishName}).
			Where(`(personal_workspace_owner_id = ? OR (personal_workspace_owner_id = '' AND description = ?
				AND created_at BETWEEN ? AND ?))`, id, types.DefaultPersonalWorkspaceDescription,
				user.CreatedAt.Add(-time.Minute), user.CreatedAt).
			Where(`EXISTS (SELECT 1 FROM tenant_members AS m WHERE m.tenant_id = tenants.id
				AND m.user_id = ? AND m.role = 'owner' AND m.status = 'active' AND m.deleted_at IS NULL)`, id).
			Where(`NOT EXISTS (SELECT 1 FROM tenant_members AS m WHERE m.tenant_id = tenants.id
				AND m.user_id <> ? AND m.status = 'active' AND m.deleted_at IS NULL)`, id).
			Where(`NOT EXISTS (SELECT 1 FROM users AS u WHERE u.tenant_id = tenants.id
				AND u.id <> ? AND u.deleted_at IS NULL)`, id).
			Updates(map[string]any{
				"name":                        gorm.Expr("CASE WHEN name = ? THEN ? ELSE ? END", oldName, newName, username),
				"personal_workspace_owner_id": id,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			var workspace types.Tenant
			if err := tx.Select("name").First(&workspace, user.TenantID).Error; err != nil {
				return err
			}
			change.Workspace = &types.WorkspaceNameChange{ID: user.TenantID, Name: workspace.Name}
		}
		return nil
	})
	return change, err
}
