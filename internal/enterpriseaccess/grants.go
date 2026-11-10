// Package enterpriseaccess resolves explicit workspace grants for employees.
package enterpriseaccess

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Action string

var ErrUnknownAction = errors.New("unknown workspace action")

const (
	EnterWorkspace    Action = "space.enter"
	ReadKnowledge     Action = "kb.read"
	WriteKnowledge    Action = "kb.write"
	RunAgent          Action = "agent.run"
	ConfigureAgent    Action = "agent.configure"
	DownloadFile      Action = "file.download"
	ExportReport      Action = "report.export"
	UseResources      Action = "resources.use"
	MaintainKnowledge Action = "knowledge.maintain"
	ExportResources   Action = "resources.export"
)

type GrantSource struct {
	GrantID   string `json:"grant_id"`
	Kind      string `json:"kind"`
	SubjectID string `json:"subject_id"`
}

// LookupWorkspaceGrants resolves access sources in one database snapshot.
// Callers must supply the authenticated user's ID, a trusted workspace ID and
// the current decision time. An empty result grants no access. This lookup
// covers only employee/guest grants, and does not replace resource, channel,
// or system-superadministrator policy checks.
func LookupWorkspaceGrants(
	ctx context.Context, db *sql.DB, userID string, workspaceID uint64, action Action, now time.Time,
) ([]GrantSource, error) {
	if !validAction(action) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownAction, action)
	}

	rows, err := db.QueryContext(ctx, lookupWorkspaceGrantsSQL, userID, workspaceID, string(action), now.Unix())
	if err != nil {
		return nil, fmt.Errorf("query workspace grants: %w", err)
	}
	defer rows.Close()

	sources := []GrantSource{}
	for rows.Next() {
		var source GrantSource
		if err := rows.Scan(&source.GrantID, &source.Kind, &source.SubjectID); err != nil {
			return nil, fmt.Errorf("scan workspace grant source: %w", err)
		}
		sources = append(sources, source)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read workspace grant sources: %w", err)
	}
	return sources, nil
}

func validAction(action Action) bool {
	switch action {
	case EnterWorkspace, ReadKnowledge, WriteKnowledge, RunAgent, ConfigureAgent, DownloadFile, ExportReport,
		UseResources, MaintainKnowledge, ExportResources:
		return true
	default:
		return false
	}
}

const lookupWorkspaceGrantsSQL = `
WITH RECURSIVE request AS (
    SELECT CAST($1 AS VARCHAR(36)) AS user_id, CAST($2 AS BIGINT) AS workspace_id,
           CAST($3 AS VARCHAR(64)) AS action, CAST($4 AS BIGINT) AS decision_time
), person AS (
    SELECT ep.user_id, ep.guest
    FROM request r
    JOIN enterprise_people ep ON ep.user_id = r.user_id AND ep.active
    JOIN users u ON u.id = ep.user_id AND u.is_active AND u.deleted_at IS NULL
), direct_departments AS (
    SELECT d.id, d.parent_id
    FROM person p
    JOIN enterprise_department_people dp ON dp.user_id = p.user_id
    JOIN enterprise_departments d ON d.id = dp.department_id AND d.active
    WHERE NOT p.guest
), departments AS (
    SELECT id, parent_id FROM direct_departments
    UNION
    SELECT parent.id, parent.parent_id
    FROM departments child
    JOIN enterprise_departments parent ON parent.id = child.parent_id AND parent.active
), projects AS (
    SELECT pr.id
    FROM person p
    JOIN enterprise_project_people pp ON pp.user_id = p.user_id
    JOIN enterprise_projects pr ON pr.id = pp.project_id AND pr.active
    CROSS JOIN request r
    WHERE pr.starts_at <= r.decision_time
      AND (pr.expires_at IS NULL OR pr.expires_at > r.decision_time)
      AND (pp.expires_at IS NULL OR pp.expires_at > r.decision_time)
)
SELECT g.id,
       CASE WHEN g.user_id IS NOT NULL THEN 'person'
            WHEN g.department_id IS NOT NULL THEN 'department'
            WHEN g.project_id IS NOT NULL THEN 'project'
            ELSE 'all_employees' END,
       COALESCE(g.user_id, g.department_id, g.project_id, '')
FROM request r
JOIN tenants t ON t.id = r.workspace_id AND t.deleted_at IS NULL AND t.status = 'active'
JOIN enterprise_workspace_grants g ON g.workspace_id = t.id AND (
    g.action = r.action
    OR (g.action = 'resources.use' AND r.action IN ('space.enter', 'kb.read', 'agent.run'))
    OR (g.action = 'knowledge.maintain' AND r.action = 'kb.write')
    OR (g.action = 'resources.export' AND r.action IN ('file.download', 'report.export'))
)
CROSS JOIN person p
WHERE g.revoked_at IS NULL
  AND g.starts_at <= r.decision_time
  AND (g.expires_at IS NULL OR g.expires_at > r.decision_time)
  AND (g.user_id = p.user_id
       OR (g.all_employees AND NOT p.guest)
       OR g.project_id IN (SELECT id FROM projects)
       OR g.department_id IN (SELECT id FROM direct_departments)
       OR (g.include_subdepartments AND g.department_id IN (SELECT id FROM departments)))
ORDER BY g.id
`
