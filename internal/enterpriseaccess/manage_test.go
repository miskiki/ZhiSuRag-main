//go:build cgo

package enterpriseaccess

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"
)

func TestAdministrativeChangesAndRevocation(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`
CREATE TABLE tenants (id INTEGER PRIMARY KEY, status TEXT DEFAULT 'active', deleted_at TEXT);
CREATE TABLE users (id VARCHAR(36) PRIMARY KEY, username TEXT DEFAULT 'Employee', is_active BOOLEAN DEFAULT TRUE, deleted_at TEXT);
INSERT INTO tenants (id) VALUES (1);
INSERT INTO users (id) VALUES ('employee'), ('superadmin');`); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile("../../migrations/sqlite/000015_enterprise_access.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	now := time.Unix(100, 0)
	active := true
	change := func(c Change) (int64, error) {
		c.Reason = "integration test"
		return ApplyChange(ctx, db, "superadmin", c, now)
	}
	if _, err := change(Change{Operation: "person.set", UserID: "employee", Active: &active}); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("missing profile: %v", err)
	}
	for index, c := range []Change{
		{Operation: "profile.set", Name: "Example"},
		{Operation: "person.set", UserID: "employee", Active: &active},
		{Operation: "department.set", ID: "parent", Name: "Parent", Active: &active},
		{Operation: "department.set", ID: "child", DepartmentID: "parent", Name: "Child", Active: &active},
		{Operation: "department.member.set", DepartmentID: "child", UserID: "employee", Active: &active, PrimaryDepartment: true},
		{Operation: "grant.add", ID: "grant", WorkspaceID: 1, DepartmentID: "parent", IncludeSubdepartments: true, Action: ReadKnowledge},
	} {
		if revision, err := change(c); err != nil || revision != int64(index+1) {
			t.Fatalf("%s: revision %d, error %v", c.Operation, revision, err)
		}
	}
	if _, err := change(Change{Operation: "department.set", ID: "parent", DepartmentID: "child", Name: "Parent", Active: &active}); !errors.Is(err, ErrInvalidChange) {
		t.Fatalf("cycle: %v", err)
	}
	if _, err := change(Change{Operation: "grant.add", ID: "invalid", WorkspaceID: 1, UserID: "employee", AllEmployees: true, Action: ReadKnowledge}); !errors.Is(err, ErrInvalidChange) {
		t.Fatalf("multiple grant subjects: %v", err)
	}
	if _, err := change(Change{Operation: "grant.add", ID: "invalid", WorkspaceID: 1, AllEmployees: true, Action: WriteKnowledge}); !errors.Is(err, ErrInvalidChange) {
		t.Fatalf("all-employee write grant: %v", err)
	}
	sources, err := LookupWorkspaceGrants(ctx, db, "employee", 1, ReadKnowledge, now)
	if err != nil || len(sources) != 1 || sources[0].GrantID != "grant" {
		t.Fatalf("before revocation: %v, %v", sources, err)
	}
	grants, _, err := ListWorkspaceGrants(ctx, db, 1, "", now)
	if err != nil || len(grants) != 1 || grants[0].Subject != "Parent" {
		t.Fatalf("list grants: %v, %v", grants, err)
	}
	if _, err := change(Change{Operation: "grant.add", ID: "retry", WorkspaceID: 1, DepartmentID: "parent", IncludeSubdepartments: true, Action: ReadKnowledge}); !errors.Is(err, ErrGrantExists) {
		t.Fatalf("retry created a duplicate grant: %v", err)
	}
	subjects, err := SearchSubjects(ctx, db, "department", "par")
	if err != nil || len(subjects) != 1 || subjects[0].ID != "parent" {
		t.Fatalf("search subjects: %v, %v", subjects, err)
	}
	if _, err := change(Change{Operation: "grant.revoke", ID: "grant", WorkspaceID: 2}); !errors.Is(err, ErrInvalidChange) {
		t.Fatalf("cross-workspace revoke: %v", err)
	}
	if revision, err := change(Change{Operation: "grant.revoke", ID: "grant", WorkspaceID: 1}); err != nil || revision != 7 {
		t.Fatalf("revoke: revision %d, error %v", revision, err)
	}
	sources, err = LookupWorkspaceGrants(ctx, db, "employee", 1, ReadKnowledge, now)
	if err != nil || len(sources) != 0 {
		t.Fatalf("after revocation: %v, %v", sources, err)
	}
	if _, err := change(Change{Operation: "grant.add", ID: "configuration", WorkspaceID: 1, UserID: "employee", Action: ConfigureAgent}); !errors.Is(err, ErrInvalidChange) {
		t.Fatalf("internal configuration delegated through grant: %v", err)
	}
	if _, err := change(Change{Operation: "grant.add", ID: "usage", WorkspaceID: 1, UserID: "employee", Action: UseResources}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []Action{EnterWorkspace, ReadKnowledge, RunAgent} {
		sources, err := LookupWorkspaceGrants(ctx, db, "employee", 1, action, now)
		if err != nil || len(sources) != 1 {
			t.Fatalf("usage permission %s: %v, %v", action, sources, err)
		}
	}
	for _, action := range []Action{ConfigureAgent, DownloadFile, WriteKnowledge} {
		sources, err := LookupWorkspaceGrants(ctx, db, "employee", 1, action, now)
		if err != nil || len(sources) != 0 {
			t.Fatalf("usage permission expanded to %s: %v, %v", action, sources, err)
		}
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM enterprise_access_audit WHERE actor_id = 'superadmin'").Scan(&count); err != nil || count != 8 {
		t.Fatalf("audit count %d, error %v", count, err)
	}
}
