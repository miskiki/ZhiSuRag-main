package enterpriseaccess

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrOrganizationScope = errors.New("organization action outside delegated scope")

func organizationOperation(operation string) bool {
	switch operation {
	case "executive.set", "department.set", "project.set", "department.lead.set", "project.lead.set",
		"department.member.set", "project.member.set", "department.rename", "project.rename":
		return true
	}
	return false
}

const organizationScopeSQL = `
WITH RECURSIVE input AS (
    SELECT CAST($1 AS VARCHAR(36)) AS actor, CAST($2 AS BIGINT) AS at
), employee AS (
    SELECT p.user_id FROM input i JOIN enterprise_people p ON p.user_id = i.actor
    JOIN users u ON u.id = p.user_id
    WHERE p.active AND NOT p.guest AND u.is_active AND u.deleted_at IS NULL
), executive AS (
    SELECT x.user_id FROM enterprise_executives x JOIN employee e ON e.user_id = x.user_id
), active_departments AS (
    SELECT id, parent_id FROM enterprise_departments WHERE active AND parent_id IS NULL
    UNION
    SELECT d.id, d.parent_id FROM enterprise_departments d JOIN active_departments a ON a.id = d.parent_id WHERE d.active
), managed_roots AS (
    SELECT m.department_id FROM enterprise_department_people m
    JOIN employee e ON e.user_id = m.user_id
    JOIN active_departments d ON d.id = m.department_id
    WHERE m.is_lead
), departments AS (
    SELECT department_id FROM managed_roots
    UNION
    SELECT d.id FROM active_departments d JOIN departments p ON p.department_id = d.parent_id
), projects AS (
    SELECT m.project_id FROM enterprise_project_people m
    JOIN employee e ON e.user_id = m.user_id
    JOIN enterprise_projects p ON p.id = m.project_id CROSS JOIN input i
    WHERE m.is_lead AND p.active AND p.starts_at <= i.at
      AND (p.expires_at IS NULL OR p.expires_at > i.at)
      AND (m.expires_at IS NULL OR m.expires_at > i.at)
)
`

func CanCreateAccountSpace(ctx context.Context, db *sql.DB, actor string, now time.Time) (bool, error) {
	var allowed bool
	err := db.QueryRowContext(ctx, organizationScopeSQL+`
		SELECT EXISTS(SELECT 1 FROM executive)
		    OR EXISTS(SELECT 1 FROM managed_roots)
		    OR EXISTS(SELECT 1 FROM projects)`, actor, now.Unix()).Scan(&allowed)
	return allowed, err
}

func authorizeOrganizationChange(ctx context.Context, tx *sql.Tx, actor string, change Change, at int64, systemAdmin bool) error {
	if systemAdmin {
		return nil
	}
	if change.Operation == "executive.set" {
		return ErrOrganizationScope
	}
	query := organizationScopeSQL + "SELECT EXISTS (SELECT 1 FROM executive)"
	args := []any{actor, at}
	switch change.Operation {
	case "department.set":
		query += ` OR (EXISTS (SELECT 1 FROM departments WHERE department_id = $3)
AND NOT EXISTS (SELECT 1 FROM managed_roots WHERE department_id = $4)
AND (NOT EXISTS (SELECT 1 FROM enterprise_departments WHERE id = $4)
     OR EXISTS (SELECT 1 FROM departments WHERE department_id = $4)))`
		args = append(args, change.DepartmentID, change.ID)
	case "department.lead.set":
		query += ` OR (EXISTS (SELECT 1 FROM departments WHERE department_id = $3)
AND NOT EXISTS (SELECT 1 FROM managed_roots WHERE department_id = $3)
AND $4 <> (SELECT actor FROM input)
AND NOT EXISTS (SELECT 1 FROM enterprise_executives WHERE user_id = $4))`
		args = append(args, change.DepartmentID, change.UserID)
	case "department.rename":
		query += ` OR EXISTS (SELECT 1 FROM departments WHERE department_id = $3)`
		args = append(args, change.DepartmentID)
	case "project.rename":
		query += ` OR EXISTS (SELECT 1 FROM projects WHERE project_id = $3)`
		args = append(args, change.ProjectID)
	case "department.member.set":
		query += ` OR (EXISTS (SELECT 1 FROM departments WHERE department_id = $3)
AND (NOT EXISTS (SELECT 1 FROM enterprise_department_people WHERE department_id = $3 AND user_id = $4 AND is_lead)
     OR NOT EXISTS (SELECT 1 FROM managed_roots WHERE department_id = $3))
AND NOT EXISTS (SELECT 1 FROM enterprise_executives WHERE user_id = $4)
AND $4 <> (SELECT actor FROM input) AND NOT CAST($5 AS BOOLEAN))`
		args = append(args, change.DepartmentID, change.UserID, change.PrimaryDepartment)
	case "project.member.set":
		query += ` OR (EXISTS (SELECT 1 FROM projects WHERE project_id = $3)
AND NOT EXISTS (SELECT 1 FROM enterprise_project_people WHERE project_id = $3 AND user_id = $4 AND is_lead)
AND $4 <> (SELECT actor FROM input))`
		args = append(args, change.ProjectID, change.UserID)
	}
	var allowed bool
	if err := tx.QueryRowContext(ctx, query, args...).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return ErrOrganizationScope
	}
	return nil
}

type OrganizationGroup struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	ParentID       string `json:"parent_id"`
	CanCreateChild bool   `json:"can_create_child"`
	CanAppoint     bool   `json:"can_appoint"`
	CanDeactivate  bool   `json:"can_deactivate"`
}

type OrganizationOverview struct {
	CanManageStructure bool                `json:"can_manage_structure"`
	Groups             []OrganizationGroup `json:"groups"`
}

type OrganizationMember struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Lead   bool            `json:"lead"`
	Labels []IdentityLabel `json:"labels,omitempty"`
}

func ListOrganizationGroupMembers(ctx context.Context, db *sql.DB, actor, kind, id, after string, now time.Time, systemAdmin bool) ([]OrganizationMember, error) {
	if (kind != "department" && kind != "project") || id == "" || len(id) > 36 || len(after) > 36 {
		return nil, ErrInvalidChange
	}
	rows, err := db.QueryContext(ctx, organizationScopeSQL+`
, requested AS (
    SELECT CAST($3 AS VARCHAR(36)) AS kind, CAST($4 AS VARCHAR(36)) AS id,
           CAST($5 AS VARCHAR(36)) AS cursor, CAST($6 AS BOOLEAN) AS admin
), allowed AS (
    SELECT r.* FROM requested r WHERE
      (r.kind = 'department' AND EXISTS (SELECT 1 FROM enterprise_departments d WHERE d.id = r.id AND d.active)
       AND (r.admin OR EXISTS (SELECT 1 FROM executive) OR EXISTS (SELECT 1 FROM departments WHERE department_id = r.id)))
      OR
      (r.kind = 'project' AND EXISTS (SELECT 1 FROM enterprise_projects p WHERE p.id = r.id AND p.active)
       AND (r.admin OR EXISTS (SELECT 1 FROM executive) OR EXISTS (SELECT 1 FROM projects WHERE project_id = r.id)))
), roster AS (
    SELECT m.user_id, m.is_lead FROM enterprise_department_people m
    JOIN allowed a ON a.kind = 'department' AND a.id = m.department_id
    UNION ALL
    SELECT m.user_id, m.is_lead FROM enterprise_project_people m
    JOIN allowed a ON a.kind = 'project' AND a.id = m.project_id CROSS JOIN input i
    WHERE m.expires_at IS NULL OR m.expires_at > i.at
), page AS (
    SELECT u.id, u.username, r.is_lead FROM roster r
    JOIN users u ON u.id = r.user_id JOIN enterprise_people p ON p.user_id = u.id CROSS JOIN allowed a
    WHERE u.id > a.cursor AND u.is_active AND u.deleted_at IS NULL AND p.active
    ORDER BY u.id LIMIT 51
)
SELECT COALESCE(p.id, ''), COALESCE(p.username, ''), COALESCE(p.is_lead, FALSE)
FROM allowed a LEFT JOIN page p ON TRUE ORDER BY p.id`, actor, now.Unix(), kind, id, after, systemAdmin)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []OrganizationMember{}
	permitted := false
	for rows.Next() {
		permitted = true
		var member OrganizationMember
		if err := rows.Scan(&member.ID, &member.Name, &member.Lead); err != nil {
			return nil, err
		}
		if member.ID != "" {
			members = append(members, member)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !permitted {
		return nil, ErrOrganizationScope
	}
	rows.Close()
	ids := make([]string, len(members))
	for i := range members {
		ids[i] = members[i].ID
	}
	labels, err := identityLabels(ctx, db, actor, ids, now, systemAdmin)
	if err != nil {
		return nil, err
	}
	for i := range members {
		members[i].Labels = labels[members[i].ID]
	}
	return members, nil
}

func GetOrganizationOverview(ctx context.Context, db *sql.DB, actor string, now time.Time, systemAdmin bool) (OrganizationOverview, error) {
	out := OrganizationOverview{Groups: []OrganizationGroup{}}
	rows, err := db.QueryContext(ctx, organizationScopeSQL+`
, authority AS (
    SELECT CAST($3 AS BOOLEAN) OR EXISTS (SELECT 1 FROM executive) AS manage
), groups AS (
    SELECT 'department' AS kind, d.id, d.name, COALESCE(d.parent_id, '') AS parent_id
    FROM enterprise_departments d CROSS JOIN authority a
    WHERE d.active AND (a.manage OR d.id IN (SELECT department_id FROM departments))
    UNION ALL
    SELECT 'project', p.id, p.name, '' FROM enterprise_projects p CROSS JOIN authority a
    WHERE p.active AND (a.manage OR p.id IN (SELECT project_id FROM projects))
)
SELECT a.manage, COALESCE(g.kind, ''), COALESCE(g.id, ''), COALESCE(g.name, ''), COALESCE(g.parent_id, ''),
       g.kind = 'department',
       a.manage OR (g.kind = 'department' AND g.id NOT IN (SELECT department_id FROM managed_roots)),
       a.manage OR (g.kind = 'department' AND g.id NOT IN (SELECT department_id FROM managed_roots))
FROM authority a LEFT JOIN groups g ON TRUE ORDER BY g.kind, g.name, g.id`, actor, now.Unix(), systemAdmin)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var group OrganizationGroup
		var child, appoint, deactivate sql.NullBool
		if err := rows.Scan(&out.CanManageStructure, &group.Kind, &group.ID, &group.Name, &group.ParentID, &child, &appoint, &deactivate); err != nil {
			return out, err
		}
		if group.ID != "" {
			group.CanCreateChild, group.CanAppoint, group.CanDeactivate = child.Bool, appoint.Bool, deactivate.Bool
			out.Groups = append(out.Groups, group)
		}
	}
	return out, rows.Err()
}

// ListOrganizationPeople returns only directory rows in the caller's current scope.
func ListOrganizationPeople(ctx context.Context, db *sql.DB, actor, after string, now time.Time, systemAdmin bool) ([]SubjectOption, error) {
	rows, err := db.QueryContext(ctx, organizationScopeSQL+`
SELECT u.id, u.username, u.email FROM users u CROSS JOIN input i
WHERE u.deleted_at IS NULL AND u.id > $3 AND (
    CAST($4 AS BOOLEAN) OR u.id = i.actor OR
    (u.is_active AND (NOT EXISTS (SELECT 1 FROM enterprise_people p WHERE p.user_id=u.id)
                     OR EXISTS (SELECT 1 FROM enterprise_people p WHERE p.user_id = u.id AND p.active AND NOT p.guest))
     AND (EXISTS (SELECT 1 FROM executive)
          OR EXISTS (SELECT 1 FROM enterprise_department_people m JOIN departments d ON d.department_id = m.department_id WHERE m.user_id = u.id)
          OR EXISTS (SELECT 1 FROM enterprise_project_people m JOIN projects p ON p.project_id = m.project_id
                     WHERE m.user_id = u.id AND (m.expires_at IS NULL OR m.expires_at > i.at))))
)
ORDER BY u.id LIMIT 51`, actor, now.Unix(), after, systemAdmin)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []SubjectOption{}
	for rows.Next() {
		var person SubjectOption
		if err := rows.Scan(&person.ID, &person.Name, &person.Email); err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	ids := make([]string, len(people))
	for i := range people {
		ids[i] = people[i].ID
	}
	labels, err := identityLabels(ctx, db, actor, ids, now, systemAdmin)
	if err != nil {
		return nil, err
	}
	for i := range people {
		people[i].Labels = labels[people[i].ID]
	}
	return people, nil
}
