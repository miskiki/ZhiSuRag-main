package router

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var errAccountSpaceDenied = errors.New("account space access denied")
var errAccountSpaceConflict = errors.New("account space operation conflicts with current state")

type accountSpace struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Role        string `json:"role"`
	Searchable  bool   `json:"searchable"`
	Status      string `json:"status"`
}

type accountSpacePerson struct {
	UserID        string `json:"user_id"`
	TenantID      uint64 `json:"tenant_id"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	Role          string `json:"role,omitempty"`
	Message       string `json:"message,omitempty"`
	WorkspaceRole string `json:"workspace_role,omitempty"`
}

func registerAccountSpaceRoutes(r *gin.RouterGroup, db *sql.DB, guards *rbacGuards) {
	spaces := r.Group("/enterprise/account-spaces", middleware.DenyAPIKeyPrincipal(), guards.Viewer())
	spaces.Use(func(c *gin.Context) {
		p, ok := types.PrincipalFromContext(c.Request.Context())
		tenant, _ := types.TenantIDFromContext(c.Request.Context())
		if !ok || p.Type != types.PrincipalWebUser || tenant == 0 {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	})
	spaces.GET("", func(c *gin.Context) {
		ctx, user, tenant := accountSpaceCaller(c)
		allowed, err := canCreateAccountSpace(ctx, db, user)
		if err != nil {
			accountSpaceResult(c, err)
			return
		}
		rows, err := db.QueryContext(ctx, `
			SELECT o.id,o.name,COALESCE(o.description,''),COALESCE(m.role,''),COALESCE(a.status,''),o.searchable
			FROM organizations o
			LEFT JOIN organization_account_members m ON m.organization_id=o.id AND m.user_id=$1 AND m.tenant_id=$2
			LEFT JOIN organization_account_requests a ON a.organization_id=o.id AND a.user_id=$1 AND a.tenant_id=$2
			WHERE o.account_scoped AND o.deleted_at IS NULL
			  AND (o.searchable OR m.user_id IS NOT NULL OR a.user_id IS NOT NULL)
			  AND (m.user_id IS NOT NULL OR a.user_id IS NOT NULL OR o.name ILIKE $3)
			ORDER BY (m.user_id IS NOT NULL) DESC, o.name, o.id LIMIT 100`, user, tenant, "%"+strings.TrimSpace(c.Query("q"))+"%")
		if err != nil {
			accountSpaceResult(c, err)
			return
		}
		defer rows.Close()
		items := []accountSpace{}
		for rows.Next() {
			var item accountSpace
			if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Role, &item.Status, &item.Searchable); err != nil {
				accountSpaceResult(c, err)
				return
			}
			items = append(items, item)
		}
		if rows.Err() != nil {
			accountSpaceResult(c, rows.Err())
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": items, "can_create": allowed})
	})
	spaces.POST("", func(c *gin.Context) {
		ctx, user, tenant := accountSpaceCaller(c)
		var in struct {
			Name        string `json:"name" binding:"required,max=255"`
			Description string `json:"description" binding:"max=1000"`
			Searchable  bool   `json:"searchable"`
		}
		if c.ShouldBindJSON(&in) != nil || strings.TrimSpace(in.Name) == "" {
			c.JSON(400, gin.H{"message": "请输入空间名称"})
			return
		}
		allowed, err := canCreateAccountSpace(ctx, db, user)
		if err != nil {
			accountSpaceResult(c, err)
			return
		}
		if !allowed {
			accountSpaceResult(c, errAccountSpaceDenied)
			return
		}
		id := uuid.NewString()
		err = accountSpaceTransaction(ctx, db, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `INSERT INTO organizations(id,name,description,owner_id,owner_tenant_id,account_scoped,searchable,require_approval,member_limit)
				VALUES($1,$2,$3,$4,$5,TRUE,$6,TRUE,0)`, id, strings.TrimSpace(in.Name), in.Description, user, tenant, in.Searchable); err != nil {
				return err
			}
			return writeAccountSpaceMember(ctx, tx, id, user, tenant, types.OrgRoleAdmin, false)
		})
		if err != nil {
			accountSpaceResult(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"id": id})
	})
	spaces.PUT("/:id", func(c *gin.Context) {
		ctx, user, tenant := accountSpaceCaller(c)
		id := c.Param("id")
		var in struct {
			Name        string `json:"name" binding:"required,max=255"`
			Description string `json:"description" binding:"max=1000"`
			Searchable  *bool  `json:"searchable" binding:"required"`
		}
		if c.ShouldBindJSON(&in) != nil || strings.TrimSpace(in.Name) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"message": "请输入空间名称及申请设置"})
			return
		}
		err := accountSpaceTransaction(ctx, db, func(tx *sql.Tx) error {
			if _, _, err := requireAccountSpaceAdmin(ctx, tx, id, user, tenant); err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, `UPDATE organizations SET name=$2, description=$3, searchable=$4, updated_at=CURRENT_TIMESTAMP WHERE id=$1 AND account_scoped`,
				id, strings.TrimSpace(in.Name), in.Description, *in.Searchable)
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err == nil && count == 0 {
				return errAccountSpaceDenied
			}
			return err
		})
		accountSpaceResult(c, err)
	})
	spaces.POST("/:id/applications", func(c *gin.Context) {
		ctx, user, tenant := accountSpaceCaller(c)
		var in struct {
			Message string `json:"message" binding:"required,max=1000"`
		}
		if c.ShouldBindJSON(&in) != nil || strings.TrimSpace(in.Message) == "" {
			c.JSON(400, gin.H{"message": "请输入申请用途"})
			return
		}
		id := c.Param("id")
		err := accountSpaceTransaction(ctx, db, func(tx *sql.Tx) error {
			_, _, visible, err := lockAccountSpace(ctx, tx, id)
			if err != nil {
				return err
			}
			if !visible {
				return errAccountSpaceDenied
			}
			var employee bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM enterprise_people WHERE user_id=$1 AND active AND NOT guest)`, user).Scan(&employee); err != nil {
				return err
			}
			if !employee {
				return errAccountSpaceDenied
			}
			var member bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM organization_account_members WHERE organization_id=$1 AND user_id=$2 AND tenant_id=$3)`, id, user, tenant).Scan(&member); err != nil {
				return err
			}
			if member {
				return errAccountSpaceConflict
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO organization_account_requests(organization_id,user_id,tenant_id,message,status)
				VALUES ($1,$2,$3,$4,'pending') ON CONFLICT(organization_id,user_id,tenant_id) DO UPDATE SET
				message=excluded.message,status='pending' WHERE organization_account_requests.status<>'pending'`, id, user, tenant, strings.TrimSpace(in.Message))
			return err
		})
		accountSpaceResult(c, err)
	})
	spaces.GET("/:id/members", func(c *gin.Context) {
		ctx, user, tenant := accountSpaceCaller(c)
		id := c.Param("id")
		err := accountSpaceTransaction(ctx, db, func(tx *sql.Tx) error {
			owner, ownerTenant, err := requireAccountSpaceAdmin(ctx, tx, id, user, tenant)
			if err != nil {
				return err
			}
			members, err := listAccountSpacePeople(ctx, tx, id, false)
			if err != nil {
				return err
			}
			requests, err := listAccountSpacePeople(ctx, tx, id, true)
			if err != nil {
				return err
			}
			c.Set("accountSpacePeople", gin.H{"members": members, "requests": requests, "owner_id": owner, "owner_tenant_id": ownerTenant})
			return nil
		})
		if err != nil {
			accountSpaceResult(c, err)
			return
		}
		data, _ := c.Get("accountSpacePeople")
		c.JSON(200, data)
	})
	spaces.GET("/:id/employees", func(c *gin.Context) {
		ctx, user, tenant := accountSpaceCaller(c)
		id := c.Param("id")
		items := []accountSpacePerson{}
		err := accountSpaceTransaction(ctx, db, func(tx *sql.Tx) error {
			if _, _, err := requireAccountSpaceAdmin(ctx, tx, id, user, tenant); err != nil {
				return err
			}
			rows, err := tx.QueryContext(ctx, `WITH RECURSIVE active_departments AS (
				SELECT id FROM enterprise_departments WHERE active AND parent_id IS NULL
				UNION ALL SELECT d.id FROM enterprise_departments d JOIN active_departments p ON p.id=d.parent_id WHERE d.active
			)
			SELECT u.id,u.tenant_id,u.username,u.email,t.role FROM users u
			JOIN enterprise_people e ON e.user_id=u.id AND e.active AND NOT e.guest
			JOIN tenant_members t ON t.user_id=u.id AND t.tenant_id=u.tenant_id AND t.status='active' AND t.deleted_at IS NULL
			WHERE u.is_active AND u.deleted_at IS NULL AND u.id<>$2
			AND NOT EXISTS (SELECT 1 FROM organization_account_members m WHERE m.organization_id=$1 AND m.user_id=u.id AND m.tenant_id=u.tenant_id)
			AND (NOT $3 OR EXISTS (SELECT 1 FROM enterprise_department_people mine
				JOIN active_departments d ON d.id=mine.department_id
				JOIN enterprise_department_people peer ON peer.department_id=mine.department_id
				WHERE mine.user_id=$2 AND peer.user_id=u.id))
			AND (strpos(lower(u.username), lower($4))>0 OR strpos(lower(u.email), lower($4))>0 OR $4='')
			ORDER BY u.username,u.id LIMIT 50`, id, user, c.Query("scope") == "department", strings.TrimSpace(c.Query("q")))
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var person accountSpacePerson
				if err := rows.Scan(&person.UserID, &person.TenantID, &person.Name, &person.Email, &person.WorkspaceRole); err != nil {
					return err
				}
				items = append(items, person)
			}
			return rows.Err()
		})
		if err != nil {
			accountSpaceResult(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": items})
	})
	spaces.PUT("/:id/members", func(c *gin.Context) {
		ctx, user, tenant := accountSpaceCaller(c)
		var in struct {
			Email      string              `json:"email" binding:"omitempty,email,max=320"`
			UserID     string              `json:"user_id" binding:"omitempty,max=36"`
			EmployeeID string              `json:"employee_id" binding:"omitempty,max=36"`
			Role       types.OrgMemberRole `json:"role"`
			TenantID   uint64              `json:"tenant_id"`
		}
		bindErr := c.ShouldBindJSON(&in)
		inviting := in.UserID == "" && in.TenantID == 0 && (in.Email == "") != (in.EmployeeID == "")
		updating := in.UserID != "" && in.TenantID != 0 && in.Email == "" && in.EmployeeID == ""
		if bindErr != nil || !in.Role.IsValid() || (!inviting && !updating) {
			c.JSON(400, gin.H{"message": "请选择有效的员工邮箱和角色"})
			return
		}
		id := c.Param("id")
		err := accountSpaceTransaction(ctx, db, func(tx *sql.Tx) error {
			owner, ownerTenant, err := requireAccountSpaceAdmin(ctx, tx, id, user, tenant)
			if err != nil {
				return err
			}
			target, targetTenant := in.UserID, in.TenantID
			if target == "" {
				err = tx.QueryRowContext(ctx, `SELECT u.id,u.tenant_id FROM users u JOIN enterprise_people p ON p.user_id=u.id
				  WHERE (($1<>'' AND lower(u.email)=lower($1) AND (u.email=$1 OR NOT EXISTS (
				    SELECT 1 FROM users peer WHERE peer.id<>u.id AND lower(peer.email)=lower($1)
				    AND peer.is_active AND peer.deleted_at IS NULL
				  ))) OR ($2<>'' AND u.id=$2))
				  AND u.is_active AND u.deleted_at IS NULL AND p.active AND NOT p.guest`, in.Email, in.EmployeeID).Scan(&target, &targetTenant)
				if err != nil {
					return err
				}
			}
			if target == owner && targetTenant == ownerTenant {
				return errAccountSpaceConflict
			}
			if in.Role == types.OrgRoleAdmin {
				var scoped bool
				if err := tx.QueryRowContext(ctx, `SELECT account_scoped FROM organizations WHERE id=$1`, id).Scan(&scoped); err != nil {
					return err
				}
				if !scoped {
					return errAccountSpaceDenied
				}
			}
			if in.TenantID != 0 {
				var exists bool
				if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM organization_account_members WHERE organization_id=$1 AND user_id=$2 AND tenant_id=$3)`, id, target, targetTenant).Scan(&exists); err != nil {
					return err
				}
				if !exists {
					return errAccountSpaceDenied
				}
			}
			if err := writeAccountSpaceMember(ctx, tx, id, target, targetTenant, in.Role, updating); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `UPDATE organization_account_requests SET status='approved' WHERE organization_id=$1 AND user_id=$2 AND tenant_id=$3 AND status='pending'`, id, target, targetTenant)
			return err
		})
		accountSpaceResult(c, err)
	})
	spaces.DELETE("/:id/members/:user_id/:tenant_id", func(c *gin.Context) {
		ctx, user, tenant := accountSpaceCaller(c)
		id, target := c.Param("id"), c.Param("user_id")
		targetTenant, parseErr := strconv.ParseUint(c.Param("tenant_id"), 10, 64)
		if parseErr != nil || targetTenant == 0 {
			c.JSON(400, gin.H{"message": "无效的成员工作空间"})
			return
		}
		err := accountSpaceTransaction(ctx, db, func(tx *sql.Tx) error {
			owner, ownerTenant, err := requireAccountSpaceAdmin(ctx, tx, id, user, tenant)
			if err != nil {
				return err
			}
			if target == owner && targetTenant == ownerTenant {
				return errAccountSpaceConflict
			}
			_, err = tx.ExecContext(ctx, `DELETE FROM organization_account_members WHERE organization_id=$1 AND user_id=$2 AND tenant_id=$3`, id, target, targetTenant)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `DELETE FROM organization_account_requests WHERE organization_id=$1 AND user_id=$2 AND tenant_id=$3 AND status='approved'`, id, target, targetTenant)
			return err
		})
		accountSpaceResult(c, err)
	})
	spaces.PUT("/:id/applications", func(c *gin.Context) {
		ctx, user, tenant := accountSpaceCaller(c)
		var in struct {
			UserID   string              `json:"user_id" binding:"required,max=36"`
			TenantID uint64              `json:"tenant_id" binding:"required"`
			Approve  *bool               `json:"approve" binding:"required"`
			Role     types.OrgMemberRole `json:"role"`
		}
		if c.ShouldBindJSON(&in) != nil || (*in.Approve && !in.Role.IsValid()) {
			c.JSON(400, gin.H{"message": "请选择有效的审批结果和角色"})
			return
		}
		id := c.Param("id")
		err := accountSpaceTransaction(ctx, db, func(tx *sql.Tx) error {
			if _, _, err := requireAccountSpaceAdmin(ctx, tx, id, user, tenant); err != nil {
				return err
			}
			status := "rejected"
			if *in.Approve {
				status = "approved"
			}
			result, err := tx.ExecContext(ctx, `UPDATE organization_account_requests SET status=$4
			  WHERE organization_id=$1 AND user_id=$2 AND tenant_id=$3 AND status='pending'`, id, in.UserID, in.TenantID, status)
			if err != nil {
				return err
			}
			count, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if count != 1 {
				return errAccountSpaceConflict
			}
			if *in.Approve {
				return writeAccountSpaceMember(ctx, tx, id, in.UserID, in.TenantID, in.Role, true)
			}
			return nil
		})
		accountSpaceResult(c, err)
	})
}

func accountSpaceCaller(c *gin.Context) (context.Context, string, uint64) {
	ctx := c.Request.Context()
	p, _ := types.PrincipalFromContext(ctx)
	return ctx, p.ID, types.MustTenantIDFromContext(ctx)
}

func canCreateAccountSpace(ctx context.Context, db *sql.DB, user string) (bool, error) {
	if types.IsSystemAdminFromContext(ctx) || types.TenantRoleFromContext(ctx).HasPermission(types.TenantRoleAdmin) {
		return true, nil
	}
	return enterpriseaccess.CanCreateAccountSpace(ctx, db, user, time.Now())
}

func accountSpaceTransaction(ctx context.Context, db *sql.DB, run func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := run(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func lockAccountSpace(ctx context.Context, tx *sql.Tx, id string) (string, uint64, bool, error) {
	var owner string
	var tenant uint64
	var visible bool
	err := tx.QueryRowContext(ctx, `SELECT owner_id,owner_tenant_id,searchable FROM organizations
		WHERE id=$1 AND account_scoped AND deleted_at IS NULL FOR UPDATE`, id).Scan(&owner, &tenant, &visible)
	return owner, tenant, visible, err
}

func requireAccountSpaceAdmin(ctx context.Context, tx *sql.Tx, id, user string, tenant uint64) (string, uint64, error) {
	var owner string
	var ownerTenant uint64
	var scoped bool
	err := tx.QueryRowContext(ctx, `SELECT owner_id,owner_tenant_id,account_scoped FROM organizations
		WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&owner, &ownerTenant, &scoped)
	if err != nil {
		return "", 0, err
	}
	if types.IsSystemAdminFromContext(ctx) {
		return owner, ownerTenant, nil
	}
	var admin bool
	if scoped {
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM organization_account_members
			WHERE organization_id=$1 AND user_id=$2 AND tenant_id=$3 AND role='admin')`, id, user, tenant).Scan(&admin)
	} else if types.TenantRoleFromContext(ctx).HasPermission(types.TenantRoleAdmin) {
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM organization_tenant_members
			WHERE organization_id=$1 AND tenant_id=$2 AND role='admin')`, id, tenant).Scan(&admin)
	}
	if err == nil && !admin {
		err = errAccountSpaceDenied
	}
	return owner, ownerTenant, err
}

func writeAccountSpaceMember(ctx context.Context, tx *sql.Tx, id, user string, tenant uint64, role types.OrgMemberRole, updateExisting bool) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO organization_account_members(organization_id,user_id,tenant_id,role)
		SELECT $1,u.id,$3,$4 FROM users u JOIN tenant_members t ON t.user_id=u.id AND t.tenant_id=$3
		JOIN enterprise_people p ON p.user_id=u.id AND p.active AND NOT p.guest
		WHERE u.id=$2 AND u.is_active AND u.deleted_at IS NULL AND t.status='active' AND t.deleted_at IS NULL
		ON CONFLICT(organization_id,user_id,tenant_id) DO UPDATE SET role=excluded.role WHERE $5`, id, user, tenant, role, updateExisting)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return errAccountSpaceConflict
	}
	return err
}

func listAccountSpacePeople(ctx context.Context, tx *sql.Tx, id string, requests bool) ([]accountSpacePerson, error) {
	query := `SELECT u.id,m.tenant_id,u.username,u.email,m.role,COALESCE(t.role,'') FROM organization_account_members m
		JOIN users u ON u.id=m.user_id LEFT JOIN tenant_members t ON t.user_id=m.user_id AND t.tenant_id=m.tenant_id AND t.status='active' AND t.deleted_at IS NULL
		WHERE m.organization_id=$1 ORDER BY u.email,m.tenant_id`
	if requests {
		query = `SELECT u.id,m.tenant_id,u.username,u.email,m.message,COALESCE(t.role,'') FROM organization_account_requests m
		JOIN users u ON u.id=m.user_id LEFT JOIN tenant_members t ON t.user_id=m.user_id AND t.tenant_id=m.tenant_id AND t.status='active' AND t.deleted_at IS NULL
		WHERE m.organization_id=$1 AND m.status='pending' ORDER BY u.email,m.tenant_id`
	}
	rows, err := tx.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []accountSpacePerson{}
	for rows.Next() {
		var item accountSpacePerson
		field := &item.Role
		if requests {
			field = &item.Message
		}
		if err := rows.Scan(&item.UserID, &item.TenantID, &item.Name, &item.Email, field, &item.WorkspaceRole); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func accountSpaceResult(c *gin.Context, err error) {
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"success": true})
	case errors.Is(err, sql.ErrNoRows):
		c.JSON(http.StatusNotFound, gin.H{"message": "空间或员工账号不存在"})
	case errors.Is(err, errAccountSpaceDenied):
		c.JSON(http.StatusForbidden, gin.H{"message": "没有此操作的权限"})
	case errors.Is(err, errAccountSpaceConflict):
		c.JSON(http.StatusConflict, gin.H{"message": "成员或申请状态已变化，请刷新后重试"})
	default:
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "空间操作失败"})
	}
}
