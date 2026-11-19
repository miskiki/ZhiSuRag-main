package enterpriseaccess

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

// This contract test runs only against an explicitly supplied acceptance DB.
// Synthetic rows live in a unique schema; restored company rows are never edited.
func TestPostgresEnterpriseReleaseContract(t *testing.T) {
	dsn := os.Getenv("ENTERPRISE_ACCEPTANCE_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("PostgreSQL acceptance DSN not supplied")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("enterprise_contract_%d", time.Now().UnixNano())
	if _, err = db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP SCHEMA " + schema + " CASCADE")
	if _, err = db.Exec("SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`CREATE TABLE users(id VARCHAR(36) PRIMARY KEY,username TEXT NOT NULL,email TEXT DEFAULT '',is_system_admin BOOLEAN DEFAULT FALSE,is_active BOOLEAN DEFAULT TRUE,deleted_at TIMESTAMPTZ);
 CREATE TABLE tenants(id INTEGER PRIMARY KEY,status TEXT DEFAULT 'active',deleted_at TIMESTAMPTZ);
 INSERT INTO tenants(id) VALUES(1);
 INSERT INTO users(id,username,is_system_admin) VALUES('admin','Administrator',TRUE),('lead','Leader',FALSE),('staff','Staff',FALSE),('executive','Executive',FALSE);`); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"000090_enterprise_access", "000091_enterprise_appointments"} {
		b, e := os.ReadFile("../../migrations/versioned/" + file + ".up.sql")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	ctx := context.Background()
	now := time.Now()
	yes, no := true, false
	if err = InitializeDirectory(ctx, db); err != nil {
		t.Fatal(err)
	}
	change := func(actor string, c Change, want error) {
		t.Helper()
		c.Reason = "release validation"
		_, e := ApplyOrganizationChange(ctx, db, actor, c, now, actor == "admin")
		if !errors.Is(e, want) {
			t.Fatalf("%s %s: %v, want %v", actor, c.Operation, e, want)
		}
	}
	change("admin", Change{Operation: "executive.set", UserID: "executive", Active: &yes}, nil)
	change("executive", Change{Operation: "department.set", ID: "root", Name: "Engineering", Active: &yes}, nil)
	change("executive", Change{Operation: "department.lead.set", DepartmentID: "root", UserID: "lead", Active: &yes}, nil)
	change("lead", Change{Operation: "department.set", ID: "child", DepartmentID: "root", Name: "Team", Active: &yes}, nil)
	change("lead", Change{Operation: "department.lead.set", DepartmentID: "child", UserID: "staff", Active: &yes}, nil)
	members, e := ListOrganizationGroupMembers(ctx, db, "lead", "department", "child", "", now, false)
	if e != nil || len(members) != 1 || !members[0].Lead {
		t.Fatalf("members: %+v %v", members, e)
	}
	labels, e := GetOwnIdentity(ctx, db, "staff", now)
	if e != nil || len(labels) == 0 || !strings.Contains(labels[0].Text, "负责人") {
		t.Fatalf("identity: %+v %v", labels, e)
	}
	people, e := ListOrganizationPeople(ctx, db, "executive", "", now, false)
	if e != nil || len(people) != 4 {
		t.Fatalf("directory: %+v %v", people, e)
	}
	audit, e := ListOrganizationAudit(ctx, db, "lead", AuditQuery{}, now, false)
	if e != nil || len(audit.Records) == 0 {
		t.Fatalf("audit: %+v %v", audit, e)
	}
	_, e = ApplyChange(ctx, db, "admin", Change{Operation: "grant.add", WorkspaceID: 1, DepartmentID: "root", IncludeSubdepartments: true, Action: UseResources, Reason: "preview"}, now)
	if e != nil {
		t.Fatal(e)
	}
	grants, e := LookupWorkspaceGrants(ctx, db, "staff", 1, ReadKnowledge, now)
	if e != nil || len(grants) != 1 {
		t.Fatalf("grant resolver: %+v %v", grants, e)
	}
	change("lead", Change{Operation: "executive.set", UserID: "lead", Active: &yes}, ErrOrganizationScope)
	change("executive", Change{Operation: "department.lead.set", DepartmentID: "child", UserID: "staff", Active: &no}, nil)
	change("staff", Change{Operation: "department.rename", DepartmentID: "child", Name: "Forbidden"}, ErrOrganizationScope)
	// A failing audit insert must undo the earlier UPDATE and revision increment.
	if _, e = db.Exec(`CREATE FUNCTION reject_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit unavailable'; END $$;
 CREATE TRIGGER reject_audit BEFORE INSERT ON enterprise_access_audit FOR EACH ROW EXECUTE FUNCTION reject_audit();`); e != nil {
		t.Fatal(e)
	}
	_, e = ApplyOrganizationChange(ctx, db, "admin", Change{Operation: "department.rename", DepartmentID: "root", Name: "Not committed", Reason: "rollback"}, now, true)
	if e == nil {
		t.Fatal("expected audit failure")
	}
	var name string
	if e = db.QueryRow(`SELECT name FROM enterprise_departments WHERE id='root'`).Scan(&name); e != nil || name != "Engineering" {
		t.Fatalf("rollback: %q %v", name, e)
	}
}
