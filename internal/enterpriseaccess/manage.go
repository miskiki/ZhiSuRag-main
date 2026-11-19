package enterpriseaccess

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidChange = errors.New("invalid enterprise access change")
var ErrNotInitialized = errors.New("enterprise profile has not been initialized")
var ErrGrantExists = errors.New("an active grant already covers this subject and operation")

// Change is the administrative command contract. IDs refer to existing users
// and spaces or to client-generated stable IDs for new directory records.
type Change struct {
	Operation             string   `json:"operation" binding:"required"`
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	UserID                string   `json:"user_id"`
	DepartmentID          string   `json:"department_id"`
	ProjectID             string   `json:"project_id"`
	WorkspaceID           uint64   `json:"workspace_id"`
	Active                *bool    `json:"active"`
	Guest                 bool     `json:"guest"`
	PrimaryDepartment     bool     `json:"primary_department"`
	AllEmployees          bool     `json:"all_employees"`
	IncludeSubdepartments bool     `json:"include_subdepartments"`
	Action                Action   `json:"action"`
	ExpiresAt             *int64   `json:"expires_at"`
	Reason                string   `json:"reason" binding:"required"`
	MemberIDs             []string `json:"member_ids,omitempty"`
}

// ApplyChange serializes directory and grant mutations through the singleton
// profile. The caller must authenticate and authorize the administrative actor.
func ApplyChange(ctx context.Context, db *sql.DB, actor string, change Change, now time.Time) (int64, error) {
	return applyChange(ctx, db, actor, change, now, false, true)
}

func ApplyOrganizationChange(ctx context.Context, db *sql.DB, actor string, change Change, now time.Time, systemAdmin bool) (int64, error) {
	if !organizationOperation(change.Operation) {
		return 0, ErrInvalidChange
	}
	return applyChange(ctx, db, actor, change, now, true, systemAdmin)
}

func applyChange(ctx context.Context, db *sql.DB, actor string, change Change, now time.Time, checkScope, systemAdmin bool) (int64, error) {
	change.Name = strings.TrimSpace(change.Name)
	change.Reason = strings.TrimSpace(change.Reason)
	if change.Operation == "grant.add" && change.ID == "" {
		change.ID = rand.Text()
	}
	if actor == "" || change.Reason == "" || len(change.Reason) > 1024 || len([]rune(change.Name)) > 255 {
		return 0, ErrInvalidChange
	}
	for _, id := range []string{change.ID, change.UserID, change.DepartmentID, change.ProjectID} {
		if len(id) > 36 || strings.TrimSpace(id) != id {
			return 0, ErrInvalidChange
		}
	}
	at := now.Unix()
	switch change.Operation {
	case "person.set", "department.set", "department.member.set", "project.set", "project.member.set",
		"executive.set", "department.lead.set", "project.lead.set":
		if change.Active == nil {
			return 0, ErrInvalidChange
		}
	}
	if change.ExpiresAt != nil && *change.ExpiresAt <= at {
		return 0, ErrInvalidChange
	}
	if len(change.MemberIDs) > 50 || (len(change.MemberIDs) > 0 && change.Operation != "department.rename" &&
		(change.Operation != "department.set" || !*change.Active)) {
		return 0, ErrInvalidChange
	}
	seen := make(map[string]bool, len(change.MemberIDs))
	for _, id := range change.MemberIDs {
		if id == "" || len(id) > 36 || strings.TrimSpace(id) != id || seen[id] {
			return 0, ErrInvalidChange
		}
		seen[id] = true
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if change.Operation == "profile.set" {
		if change.Name == "" {
			return 0, ErrInvalidChange
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO enterprise_profile (id, name) VALUES (1, $1)
ON CONFLICT (id) DO UPDATE SET name = excluded.name`, change.Name)
		if err != nil {
			return 0, err
		}
	}
	var revision int64
	err = tx.QueryRowContext(ctx, `UPDATE enterprise_profile SET revision = revision + 1 WHERE id = 1 RETURNING revision`).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotInitialized
	}
	if err != nil {
		return 0, err
	}
	if checkScope {
		if err := authorizeOrganizationChange(ctx, tx, actor, change, at, systemAdmin); err != nil {
			return 0, err
		}
	}
	memberIDs := change.MemberIDs
	change.MemberIDs = nil
	if err := applyAuditedChange(ctx, tx, actor, change, at, revision); err != nil {
		return 0, err
	}
	departmentID := change.DepartmentID
	if change.Operation == "department.set" {
		departmentID = change.ID
	}
	active := true
	for _, id := range memberIDs {
		member := Change{Operation: "department.member.set", DepartmentID: departmentID, UserID: id, Active: &active, Reason: change.Reason}
		if checkScope {
			if err := authorizeOrganizationChange(ctx, tx, actor, member, at, systemAdmin); err != nil {
				return 0, err
			}
		}
		// Adding an existing member must preserve their primary department and appointment.
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM enterprise_department_people WHERE department_id=$1 AND user_id=$2)`, departmentID, id).Scan(&exists); err != nil {
			return 0, err
		}
		if exists {
			continue
		}
		if err := tx.QueryRowContext(ctx, `UPDATE enterprise_profile SET revision = revision + 1 WHERE id = 1 RETURNING revision`).Scan(&revision); err != nil {
			return 0, err
		}
		if err := applyAuditedChange(ctx, tx, actor, member, at, revision); err != nil {
			return 0, err
		}
	}
	return revision, tx.Commit()
}

func applyAuditedChange(ctx context.Context, tx *sql.Tx, actor string, change Change, at, revision int64) error {
	audit, err := newAuditDetails(ctx, tx, actor, change)
	if err != nil {
		return err
	}
	if err := change.apply(ctx, tx, actor, at); err != nil {
		return err
	}
	audit.After, err = captureChangeState(ctx, tx, change)
	if err != nil {
		return err
	}
	details, err := json.Marshal(audit)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO enterprise_access_audit
	(revision, actor_id, operation, details, occurred_at) VALUES ($1, $2, $3, $4, $5)`,
		revision, actor, change.Operation, string(details), at)
	return err
}

func (c Change) apply(ctx context.Context, tx *sql.Tx, actor string, at int64) error {
	// In a single-company installation every active registered account starts
	// as an ordinary employee. Enrol only missing rows; never reactivate an
	// explicitly disabled employee or silently turn a guest into an employee.
	if c.UserID != "" && c.Active != nil && *c.Active && (c.Operation == "executive.set" || strings.HasSuffix(c.Operation, ".member.set") || strings.HasSuffix(c.Operation, ".lead.set")) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO enterprise_people(user_id,active,guest)
SELECT id,TRUE,FALSE FROM users WHERE id=$1 AND is_active AND deleted_at IS NULL
ON CONFLICT(user_id) DO NOTHING`, c.UserID); err != nil {
			return err
		}
	}
	var query string
	var args []any
	switch c.Operation {
	case "profile.set":
		return nil
	case "department.rename", "project.rename":
		if c.Name == "" {
			return ErrInvalidChange
		}
		query = `UPDATE enterprise_departments SET name = $1 WHERE id = $2 AND active`
		args = []any{c.Name, c.DepartmentID}
		if c.Operation == "project.rename" {
			query = `UPDATE enterprise_projects SET name = $1 WHERE id = $2 AND active`
			args = []any{c.Name, c.ProjectID}
		}
	case "executive.set":
		query = `DELETE FROM enterprise_executives WHERE user_id = $1`
		args = []any{c.UserID}
		if *c.Active {
			query = `INSERT INTO enterprise_executives (user_id)
SELECT ep.user_id FROM enterprise_people ep JOIN users u ON u.id = ep.user_id
WHERE ep.user_id = $1 AND ep.active AND NOT ep.guest AND u.is_active AND u.deleted_at IS NULL
ON CONFLICT (user_id) DO NOTHING`
		}
	case "department.lead.set", "project.lead.set":
		query = `UPDATE enterprise_department_people SET is_lead = $1 WHERE department_id = $2 AND user_id = $3
AND EXISTS (SELECT 1 FROM enterprise_people p JOIN users u ON u.id = p.user_id
WHERE p.user_id = $3 AND p.active AND NOT p.guest AND u.is_active AND u.deleted_at IS NULL)
AND EXISTS (SELECT 1 FROM enterprise_departments WHERE id = $2 AND active)`
		groupID := c.DepartmentID
		if c.Operation == "project.lead.set" {
			query = `UPDATE enterprise_project_people SET is_lead = $1 WHERE project_id = $2 AND user_id = $3`
			groupID = c.ProjectID
		}
		args = []any{c.Active, groupID, c.UserID}
		if *c.Active {
			query = `INSERT INTO enterprise_department_people (department_id,user_id,is_lead)
SELECT d.id,p.user_id,TRUE FROM enterprise_departments d CROSS JOIN enterprise_people p JOIN users u ON u.id=p.user_id
WHERE d.id=$1 AND d.active AND p.user_id=$2 AND p.active AND NOT p.guest AND u.is_active AND u.deleted_at IS NULL
ON CONFLICT (department_id,user_id) DO UPDATE SET is_lead=TRUE`
			args = []any{groupID, c.UserID}
			if c.Operation == "project.lead.set" {
				query = `WITH input AS (SELECT CAST($1 AS VARCHAR(36)) AS project,CAST($2 AS VARCHAR(36)) AS person,CAST($3 AS BIGINT) AS at)
INSERT INTO enterprise_project_people (project_id,user_id,is_lead)
SELECT pr.id,p.user_id,TRUE FROM enterprise_projects pr CROSS JOIN enterprise_people p JOIN users u ON u.id=p.user_id
WHERE pr.id=$1 AND pr.active AND pr.starts_at<=$3 AND (pr.expires_at IS NULL OR pr.expires_at>$3)
AND p.user_id=$2 AND p.active AND NOT p.guest AND u.is_active AND u.deleted_at IS NULL
ON CONFLICT (project_id,user_id) DO UPDATE SET is_lead=TRUE,expires_at=NULL`
				args = append(args, at)
			}
		}
	case "person.set":
		// Keep parameter order explicit for both SQL drivers.
		query = `WITH input AS (SELECT CAST($1 AS VARCHAR(36)) AS user_id, CAST($2 AS BOOLEAN) AS active, CAST($3 AS BOOLEAN) AS guest)
INSERT INTO enterprise_people (user_id, active, guest)
SELECT u.id, i.active, i.guest FROM input i JOIN users u ON u.id = i.user_id WHERE u.deleted_at IS NULL
ON CONFLICT (user_id) DO UPDATE SET active = excluded.active, guest = excluded.guest`
		args = []any{c.UserID, c.Active, c.Guest}
	case "department.set":
		if c.ID == "" || c.Name == "" {
			return ErrInvalidChange
		}
		if err := checkDepartmentParent(ctx, tx, c.ID, c.DepartmentID); err != nil {
			return err
		}
		if !*c.Active {
			if _, err := tx.ExecContext(ctx, `WITH RECURSIVE children AS (
SELECT id FROM enterprise_departments WHERE id = $1
UNION SELECT d.id FROM enterprise_departments d JOIN children c ON d.parent_id = c.id
) UPDATE enterprise_departments SET active = FALSE WHERE id IN (SELECT id FROM children)`, c.ID); err != nil {
				return err
			}
		}
		query = `INSERT INTO enterprise_departments (id, parent_id, name, active) VALUES ($1, NULLIF($2, ''), $3, $4)
ON CONFLICT (id) DO UPDATE SET parent_id = excluded.parent_id, name = excluded.name, active = excluded.active`
		args = []any{c.ID, c.DepartmentID, c.Name, c.Active}
	case "department.member.set":
		if *c.Active && c.PrimaryDepartment {
			if _, err := tx.ExecContext(ctx, `UPDATE enterprise_department_people SET primary_department = FALSE WHERE user_id = $1`, c.UserID); err != nil {
				return err
			}
		}
		query = `DELETE FROM enterprise_department_people WHERE department_id = $1 AND user_id = $2`
		args = []any{c.DepartmentID, c.UserID}
		if *c.Active {
			query = `WITH input AS (SELECT CAST($1 AS VARCHAR(36)) AS department,CAST($2 AS VARCHAR(36)) AS person,CAST($3 AS BOOLEAN) AS primary_department)
INSERT INTO enterprise_department_people (department_id, user_id, primary_department)
SELECT d.id,p.user_id,CAST($3 AS BOOLEAN) FROM enterprise_departments d CROSS JOIN enterprise_people p JOIN users u ON u.id=p.user_id
WHERE d.id=$1 AND d.active AND p.user_id=$2 AND p.active AND NOT p.guest AND u.is_active AND u.deleted_at IS NULL
ON CONFLICT (department_id, user_id) DO UPDATE SET primary_department = excluded.primary_department`
			args = append(args, c.PrimaryDepartment)
		}
	case "project.set":
		if c.ID == "" || c.Name == "" {
			return ErrInvalidChange
		}
		query = `INSERT INTO enterprise_projects (id, name, active, starts_at, expires_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, active = excluded.active, expires_at = excluded.expires_at`
		args = []any{c.ID, c.Name, c.Active, at, c.ExpiresAt}
	case "project.member.set":
		query = `DELETE FROM enterprise_project_people WHERE project_id = $1 AND user_id = $2`
		args = []any{c.ProjectID, c.UserID}
		if *c.Active {
			query = `INSERT INTO enterprise_project_people (project_id, user_id, expires_at) VALUES ($1, $2, $3)
ON CONFLICT (project_id, user_id) DO UPDATE SET expires_at = excluded.expires_at`
			args = append(args, c.ExpiresAt)
		}
	case "grant.add":
		if c.Action == ConfigureAgent {
			return ErrInvalidChange
		}
		if c.ID == "" || c.WorkspaceID == 0 || !validAction(c.Action) || !c.validSubject() ||
			(c.AllEmployees && c.Action != EnterWorkspace && c.Action != ReadKnowledge && c.Action != UseResources) {
			return ErrInvalidChange
		}
		// All administrative writes hold the profile row lock. The duplicate
		// check and insert therefore serialize, even when clients retry with
		// a different grant ID after losing a response.
		var exists bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (
SELECT 1 FROM enterprise_workspace_grants
WHERE workspace_id = $1 AND action = $2 AND revoked_at IS NULL
AND COALESCE(user_id, '') = $3 AND COALESCE(department_id, '') = $4
AND COALESCE(project_id, '') = $5 AND all_employees = $6 AND include_subdepartments = $7
AND (expires_at IS NULL OR expires_at > $8))`, c.WorkspaceID, string(c.Action), c.UserID,
			c.DepartmentID, c.ProjectID, c.AllEmployees, c.IncludeSubdepartments, at).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			return ErrGrantExists
		}
		query = `INSERT INTO enterprise_workspace_grants
(id, workspace_id, user_id, department_id, project_id, all_employees, include_subdepartments, action, granted_by, starts_at, expires_at)
VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), $6, $7, $8, $9, $10, $11)
ON CONFLICT (id) DO NOTHING`
		args = []any{c.ID, c.WorkspaceID, c.UserID, c.DepartmentID, c.ProjectID, c.AllEmployees, c.IncludeSubdepartments, string(c.Action), actor, at, c.ExpiresAt}
	case "grant.revoke":
		if c.WorkspaceID == 0 || c.ID == "" {
			return ErrInvalidChange
		}
		query = `UPDATE enterprise_workspace_grants SET revoked_at = $1 WHERE id = $2 AND workspace_id = $3 AND revoked_at IS NULL`
		args = []any{at, c.ID, c.WorkspaceID}
	default:
		return ErrInvalidChange
	}
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("apply %s: %w", c.Operation, err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrInvalidChange
	}
	return err
}

func (c Change) validSubject() bool {
	count := 0
	for _, id := range []string{c.UserID, c.DepartmentID, c.ProjectID} {
		if id != "" {
			count++
		}
	}
	if c.AllEmployees {
		count++
	}
	return count == 1 && (!c.IncludeSubdepartments || c.DepartmentID != "")
}

func checkDepartmentParent(ctx context.Context, tx *sql.Tx, id, parent string) error {
	if parent == "" {
		return nil
	}
	var exists, cycle bool
	err := tx.QueryRowContext(ctx, `WITH RECURSIVE ancestors AS (
	SELECT id, parent_id FROM enterprise_departments WHERE id = $1
	UNION SELECT d.id, d.parent_id FROM enterprise_departments d JOIN ancestors a ON d.id = a.parent_id
)
SELECT EXISTS (SELECT 1 FROM ancestors JOIN enterprise_departments d ON d.id=ancestors.id WHERE d.id=$1 AND d.active), EXISTS (SELECT 1 FROM ancestors WHERE id = $2)`, parent, id).Scan(&exists, &cycle)
	if err == nil && (!exists || cycle || id == parent) {
		return ErrInvalidChange
	}
	return err
}
