package enterpriseaccess

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// AuditDetails embeds the original command so historical rows remain readable.
// Snapshots deliberately contain directory/grant fields only, never account secrets.
type AuditDetails struct {
	Change
	Version          int              `json:"version"`
	ActorName        string           `json:"actor_name"`
	SubjectName      string           `json:"subject_name"`
	GroupName        string           `json:"group_name"`
	TargetDepartment string           `json:"target_department"`
	Before           []map[string]any `json:"before"`
	After            []map[string]any `json:"after"`
}

func captureChangeState(ctx context.Context, tx *sql.Tx, c Change) ([]map[string]any, error) {
	table, where, args := "", "", []any{}
	switch {
	case c.Operation == "profile.set":
		table, where = "enterprise_profile", "id = 1"
	case c.Operation == "person.set":
		table, where, args = "enterprise_people", "user_id = $1", []any{c.UserID}
	case c.Operation == "executive.set":
		table, where, args = "enterprise_executives", "user_id = $1", []any{c.UserID}
	case strings.HasPrefix(c.Operation, "department."):
		id := c.DepartmentID
		if c.Operation == "department.set" {
			id = c.ID
		}
		table, where, args = "enterprise_departments", "id = $1", []any{id}
		if c.UserID != "" {
			table, where, args = "enterprise_department_people", "department_id = $1 AND user_id = $2", []any{id, c.UserID}
		}
	case strings.HasPrefix(c.Operation, "project."):
		id := c.ProjectID
		if c.Operation == "project.set" {
			id = c.ID
		}
		table, where, args = "enterprise_projects", "id = $1", []any{id}
		if c.UserID != "" {
			table, where, args = "enterprise_project_people", "project_id = $1 AND user_id = $2", []any{id, c.UserID}
		}
	case strings.HasPrefix(c.Operation, "grant."):
		table, where, args = "enterprise_workspace_grants", "id = $1", []any{c.ID}
	default:
		return nil, ErrInvalidChange
	}
	statement := "SELECT * FROM " + table + " WHERE " + where
	if table == "enterprise_departments" {
		statement = `SELECT d.*,COALESCE(p.name,'顶级部门') AS parent_name FROM enterprise_departments d
LEFT JOIN enterprise_departments p ON p.id=d.parent_id WHERE d.id=$1`
	}
	rows, err := tx.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return nil, err
		}
		record := map[string]any{}
		for i, k := range columns {
			v := values[i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			record[k] = v
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

func newAuditDetails(ctx context.Context, tx *sql.Tx, actor string, c Change) (AuditDetails, error) {
	d := AuditDetails{Change: c, Version: 1, TargetDepartment: c.DepartmentID}
	if c.Operation == "department.set" {
		d.TargetDepartment = c.ID
	}
	if err := tx.QueryRowContext(ctx, `SELECT username FROM users WHERE id=$1`, actor).Scan(&d.ActorName); err != nil {
		return d, err
	}
	d.SubjectName = c.Name
	if c.UserID != "" {
		if err := tx.QueryRowContext(ctx, `SELECT username FROM users WHERE id=$1`, c.UserID).Scan(&d.SubjectName); err != nil {
			if err == sql.ErrNoRows {
				return d, ErrInvalidChange
			}
			return d, err
		}
	}
	var err error
	d.Before, err = captureChangeState(ctx, tx, c)
	if err != nil {
		return d, err
	}
	if c.Operation == "grant.revoke" && len(d.Before) > 0 {
		b := d.Before[0]
		d.UserID, _ = b["user_id"].(string)
		d.DepartmentID, _ = b["department_id"].(string)
		d.TargetDepartment = d.DepartmentID
		d.ProjectID, _ = b["project_id"].(string)
		if d.UserID != "" {
			if err := tx.QueryRowContext(ctx, `SELECT username FROM users WHERE id=$1`, d.UserID).Scan(&d.SubjectName); err != nil {
				return d, err
			}
		}
	}
	if d.SubjectName == "" && d.TargetDepartment != "" {
		err = tx.QueryRowContext(ctx, `SELECT name FROM enterprise_departments WHERE id=$1`, d.TargetDepartment).Scan(&d.SubjectName)
		if err == sql.ErrNoRows {
			err = nil
		}
	}
	if d.TargetDepartment != "" {
		e := tx.QueryRowContext(ctx, `SELECT name FROM enterprise_departments WHERE id=$1`, d.TargetDepartment).Scan(&d.GroupName)
		if e != nil && e != sql.ErrNoRows {
			return d, e
		}
	}
	projectID := d.ProjectID
	if c.Operation == "project.set" {
		projectID = c.ID
	}
	if projectID != "" {
		e := tx.QueryRowContext(ctx, `SELECT name FROM enterprise_projects WHERE id=$1`, projectID).Scan(&d.GroupName)
		if e != nil && e != sql.ErrNoRows {
			return d, e
		}
	}
	if d.SubjectName == "" && c.ProjectID != "" {
		err = tx.QueryRowContext(ctx, `SELECT name FROM enterprise_projects WHERE id=$1`, c.ProjectID).Scan(&d.SubjectName)
		if err == sql.ErrNoRows {
			err = nil
		}
	}
	return d, err
}

type AuditQuery struct {
	Before            int64
	UserID, Operation string
}
type AuditRecord struct {
	AuditDetails
	Revision      int64  `json:"revision"`
	ActorID       string `json:"actor_id"`
	OperationName string `json:"operation_name"`
	OccurredAt    int64  `json:"occurred_at"`
	Legacy        bool   `json:"legacy"`
}
type AuditPage struct {
	Records []AuditRecord `json:"records"`
	Next    string        `json:"next"`
}

var operationNames = map[string]string{
	"profile.set": "更新企业信息", "person.set": "调整员工状态", "executive.set": "任免企业高管",
	"department.set": "调整部门结构", "department.rename": "调整部门名称", "department.member.set": "调整部门成员", "department.lead.set": "任免部门负责人",
	"project.set": "调整项目组", "project.rename": "调整项目组名称", "project.member.set": "调整项目组成员", "project.lead.set": "任免项目组负责人",
	"grant.add": "新增授权预览规则", "grant.revoke": "撤销授权预览规则",
}

// Scan a bounded window on each request. The cursor advances across hidden rows
// as well, avoiding unbounded memory/latency and omission of later eligible rows.
func ListOrganizationAudit(ctx context.Context, db *sql.DB, actor string, q AuditQuery, now time.Time, systemAdmin bool) (AuditPage, error) {
	out := AuditPage{Records: []AuditRecord{}}
	if q.Before < 0 || len(q.UserID) > 36 || len(q.Operation) > 32 {
		return out, ErrInvalidChange
	}
	overview, err := GetOrganizationOverview(ctx, db, actor, now, systemAdmin)
	if err != nil {
		return out, err
	}
	departments, projects := map[string]bool{}, map[string]bool{}
	for _, g := range overview.Groups {
		if g.Kind == "department" {
			departments[g.ID] = true
		} else {
			projects[g.ID] = true
		}
	}
	// Ordinary users may read their own direct changes, but not internal reasons.
	rows, err := db.QueryContext(ctx, `SELECT a.revision,a.actor_id,a.operation,a.details,a.occurred_at,COALESCE(u.username,a.actor_id)
 FROM enterprise_access_audit a LEFT JOIN users u ON u.id=a.actor_id
 WHERE ($1=0 OR a.revision<$1) ORDER BY a.revision DESC LIMIT 201`, q.Before)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	scanned := 0
	var last int64
	for rows.Next() {
		if scanned == 200 || len(out.Records) == 50 {
			out.Next = strconv.FormatInt(last, 10)
			break
		}
		scanned++
		var r AuditRecord
		var operation, details, currentName string
		if err = rows.Scan(&r.Revision, &r.ActorID, &operation, &details, &r.OccurredAt, &currentName); err != nil {
			return out, err
		}
		last = r.Revision
		if err = json.Unmarshal([]byte(details), &r.AuditDetails); err != nil {
			return out, err
		}
		r.Operation = operation
		r.OperationName = operationNames[operation]
		if r.OperationName == "" {
			r.OperationName = operation
		}
		r.Legacy = r.Version == 0
		if r.ActorName == "" {
			r.ActorName = currentName
		}
		department := r.TargetDepartment
		if department == "" {
			department = r.DepartmentID
			if operation == "department.set" {
				department = r.ID
			}
		}
		project := r.ProjectID
		if operation == "project.set" {
			project = r.ID
		}
		managesRecord := overview.CanManageStructure || departments[department] || projects[project]
		allowed := managesRecord || (r.UserID != "" && r.UserID == actor)
		if !allowed || (q.UserID != "" && r.UserID != q.UserID) || (q.Operation != "" && operation != q.Operation) {
			continue
		}
		if !managesRecord {
			r.Reason = ""
		}
		out.Records = append(out.Records, r)
	}
	return out, rows.Err()
}
