package enterpriseaccess

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

type IdentityLabel struct {
	Text    string `json:"text"`
	Kind    string `json:"kind"`
	GroupID string `json:"group_id,omitempty"`
}

func identityLabels(ctx context.Context, db *sql.DB, actor string, ids []string, now time.Time, admin bool) (map[string][]IdentityLabel, error) {
	result := map[string][]IdentityLabel{}
	if len(ids) == 0 {
		return result, nil
	}
	args := []any{actor, now.Unix(), admin}
	marks := []string{}
	for _, id := range ids {
		result[id] = []IdentityLabel{}
		args = append(args, id)
		marks = append(marks, fmt.Sprintf("$%d", len(args)))
	}
	rows, err := db.QueryContext(ctx, organizationScopeSQL+`
 , identity_request AS (SELECT CAST($3 AS BOOLEAN) AS admin),
 selected AS (SELECT u.id,u.is_system_admin FROM users u WHERE u.id IN (`+strings.Join(marks, ",")+`)),
 labels AS (
 SELECT u.id,'system' AS kind,'' AS group_id,'超级管理员' AS text FROM selected u WHERE u.is_system_admin
 UNION ALL SELECT u.id,'executive','','企业高管' FROM selected u JOIN enterprise_executives x ON x.user_id=u.id
 JOIN enterprise_people ep ON ep.user_id=u.id WHERE ep.active AND NOT ep.guest
 UNION ALL SELECT u.id,'department',d.id,d.name || CASE WHEN m.is_lead THEN '负责人' ELSE '员工' END
 FROM selected u JOIN enterprise_department_people m ON m.user_id=u.id JOIN enterprise_departments d ON d.id=m.department_id
 JOIN active_departments a ON a.id=d.id CROSS JOIN input i
 WHERE CAST($3 AS BOOLEAN) OR u.id=i.actor OR EXISTS(SELECT 1 FROM executive) OR d.id IN(SELECT department_id FROM departments)
 UNION ALL SELECT u.id,'project',p.id,p.name || CASE WHEN m.is_lead THEN '负责人' ELSE '成员' END
 FROM selected u JOIN enterprise_project_people m ON m.user_id=u.id JOIN enterprise_projects p ON p.id=m.project_id CROSS JOIN input i
 WHERE p.active AND p.starts_at<=i.at AND (p.expires_at IS NULL OR p.expires_at>i.at) AND (m.expires_at IS NULL OR m.expires_at>i.at)
 AND (CAST($3 AS BOOLEAN) OR u.id=i.actor OR EXISTS(SELECT 1 FROM executive) OR p.id IN(SELECT project_id FROM projects))
 ) SELECT id,kind,group_id,text FROM labels ORDER BY id,kind,group_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var l IdentityLabel
		if err = rows.Scan(&id, &l.Kind, &l.GroupID, &l.Text); err != nil {
			return nil, err
		}
		result[id] = append(result[id], l)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		hasRole := false
		sort.SliceStable(result[id], func(i, j int) bool {
			rank := func(kind string) int {
				switch kind {
				case "system":
					return 0
				case "executive":
					return 1
				case "department":
					return 2
				default:
					return 3
				}
			}
			return rank(result[id][i].Kind) < rank(result[id][j].Kind)
		})
		for _, l := range result[id] {
			if l.Kind == "system" || l.Kind == "executive" || strings.HasSuffix(l.Text, "负责人") {
				hasRole = true
			}
		}
		if !hasRole {
			result[id] = append([]IdentityLabel{{Kind: "employee", Text: "普通员工"}}, result[id]...)
		}
	}
	return result, nil
}

func GetOwnIdentity(ctx context.Context, db *sql.DB, actor string, now time.Time) ([]IdentityLabel, error) {
	labels, err := identityLabels(ctx, db, actor, []string{actor}, now, false)
	return labels[actor], err
}
