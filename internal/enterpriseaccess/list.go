package enterpriseaccess

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

const GrantPageSize = 50

type WorkspaceGrant struct {
	ID                    string `json:"id"`
	Kind                  string `json:"kind"`
	Subject               string `json:"subject"`
	Action                Action `json:"action"`
	IncludeSubdepartments bool   `json:"include_subdepartments"`
	ExpiresAt             *int64 `json:"expires_at"`
}

func ListWorkspaceGrants(ctx context.Context, db *sql.DB, workspaceID uint64, after string, now time.Time) ([]WorkspaceGrant, string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT g.id,
       CASE WHEN g.user_id IS NOT NULL THEN 'person'
            WHEN g.department_id IS NOT NULL THEN 'department'
            WHEN g.project_id IS NOT NULL THEN 'project'
            ELSE 'all_employees' END,
       COALESCE(u.username, d.name, p.name, g.user_id, g.department_id, g.project_id, ''),
       g.action, g.include_subdepartments, g.expires_at
FROM enterprise_workspace_grants g
JOIN tenants t ON t.id = g.workspace_id AND t.deleted_at IS NULL
LEFT JOIN users u ON u.id = g.user_id
LEFT JOIN enterprise_departments d ON d.id = g.department_id
LEFT JOIN enterprise_projects p ON p.id = g.project_id
WHERE g.workspace_id = $1 AND g.id > $2 AND g.revoked_at IS NULL
  AND (g.expires_at IS NULL OR g.expires_at > $3)
ORDER BY g.id LIMIT $4`, workspaceID, after, now.Unix(), GrantPageSize+1)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	grants := []WorkspaceGrant{}
	for rows.Next() {
		var g WorkspaceGrant
		if err := rows.Scan(&g.ID, &g.Kind, &g.Subject, &g.Action, &g.IncludeSubdepartments, &g.ExpiresAt); err != nil {
			return nil, "", err
		}
		grants = append(grants, g)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(grants) > GrantPageSize {
		return grants[:GrantPageSize], grants[GrantPageSize-1].ID, nil
	}
	return grants, "", nil
}

type SubjectOption struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Email  string          `json:"email,omitempty"`
	Labels []IdentityLabel `json:"labels,omitempty"`
}

func SearchSubjects(ctx context.Context, db *sql.DB, kind, term string) ([]SubjectOption, error) {
	var query string
	switch kind {
	case "person":
		query = `SELECT u.id, u.username, u.email FROM enterprise_people e JOIN users u ON u.id = e.user_id
WHERE e.active AND u.is_active AND u.deleted_at IS NULL
AND (lower(u.username) LIKE lower($1) ESCAPE '!' OR lower(u.email) LIKE lower($1) ESCAPE '!' OR u.id = $2)
ORDER BY u.username, u.id LIMIT 30`
	case "department":
		query = `SELECT id, name, '' FROM enterprise_departments WHERE active
AND (lower(name) LIKE lower($1) ESCAPE '!' OR id = $2) ORDER BY name, id LIMIT 30`
	case "project":
		query = `SELECT id, name, '' FROM enterprise_projects WHERE active
AND (lower(name) LIKE lower($1) ESCAPE '!' OR id = $2) ORDER BY name, id LIMIT 30`
	default:
		return nil, ErrInvalidChange
	}
	pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(term) + "%"
	rows, err := db.QueryContext(ctx, query, pattern, term)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	options := []SubjectOption{}
	for rows.Next() {
		var option SubjectOption
		if err := rows.Scan(&option.ID, &option.Name, &option.Email); err != nil {
			return nil, err
		}
		options = append(options, option)
	}
	return options, rows.Err()
}
