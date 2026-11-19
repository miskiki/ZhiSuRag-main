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

func organizationDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE users(id TEXT PRIMARY KEY, username TEXT NOT NULL, email TEXT DEFAULT '', is_system_admin BOOLEAN DEFAULT FALSE, is_active BOOLEAN DEFAULT TRUE, deleted_at TEXT);
 CREATE TABLE tenants(id INTEGER PRIMARY KEY, status TEXT DEFAULT 'active', deleted_at TEXT);
 INSERT INTO tenants(id) VALUES(1);
 INSERT INTO users(id,username) VALUES('admin','Admin'),('exec','Executive'),('lead','Leader'),('childlead','Child leader'),('staff','Staff'),('outsider','Outside');`)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"000015_enterprise_access", "000016_enterprise_appointments"} {
		b, e := os.ReadFile("../../migrations/sqlite/" + file + ".up.sql")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	_, err = db.Exec(`INSERT INTO enterprise_profile(id,name) VALUES(1,'Company');
 INSERT INTO enterprise_people(user_id,active,guest) SELECT id,TRUE,FALSE FROM users;
 INSERT INTO enterprise_executives(user_id) VALUES('exec');
 INSERT INTO enterprise_departments(id,name) VALUES('root','Engineering'),('external','Other');
 INSERT INTO enterprise_department_people(department_id,user_id,is_lead) VALUES('root','lead',TRUE),('root','staff',FALSE),('external','outsider',TRUE);`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestDepartmentSaveWithMembersIsAtomic(t *testing.T) {
	db := organizationDB(t)
	ctx := context.Background()
	now := time.Unix(100, 0)
	active := true
	create := Change{Operation: "department.set", ID: "child", DepartmentID: "root", Name: "Team", Active: &active, Reason: "Staffing", MemberIDs: []string{"staff", "missing"}}
	if _, err := ApplyOrganizationChange(ctx, db, "lead", create, now, false); !errors.Is(err, ErrInvalidChange) {
		t.Fatalf("expected invalid member error, got %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM enterprise_departments WHERE id='child'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("department survived rollback: %d, %v", count, err)
	}
	create.MemberIDs = []string{"staff"}
	if _, err := ApplyOrganizationChange(ctx, db, "lead", create, now, false); err != nil {
		t.Fatal(err)
	}
	edit := Change{Operation: "department.rename", DepartmentID: "child", Name: "New name", Reason: "Team expansion", MemberIDs: []string{"staff", "childlead"}}
	if _, err := ApplyOrganizationChange(ctx, db, "lead", edit, now, false); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM enterprise_department_people WHERE department_id='child'`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("unexpected roster: %d, %v", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM enterprise_access_audit WHERE operation='department.member.set'`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected two committed member audit rows: %d, %v", count, err)
	}
}

func TestSubordinateDepartmentDelegation(t *testing.T) {
	db := organizationDB(t)
	ctx := context.Background()
	now := time.Unix(100, 0)
	yes, no := true, false
	change := func(actor string, c Change, want error) {
		t.Helper()
		c.Reason = "organization adjustment"
		_, err := ApplyOrganizationChange(ctx, db, actor, c, now, actor == "admin")
		if !errors.Is(err, want) {
			t.Fatalf("%s %s: %v, want %v", actor, c.Operation, err, want)
		}
	}
	change("lead", Change{Operation: "department.set", ID: "child", DepartmentID: "root", Name: "Child", Active: &yes}, nil)
	change("lead", Change{Operation: "department.member.set", DepartmentID: "child", UserID: "staff", Active: &yes}, nil)
	change("lead", Change{Operation: "department.lead.set", DepartmentID: "child", UserID: "staff", Active: &yes}, nil)
	change("lead", Change{Operation: "department.lead.set", DepartmentID: "root", UserID: "staff", Active: &yes}, ErrOrganizationScope)
	change("lead", Change{Operation: "department.set", ID: "external", DepartmentID: "root", Name: "Hijack", Active: &yes}, ErrOrganizationScope)
	change("lead", Change{Operation: "department.set", ID: "escape", Name: "Escape", Active: &yes}, ErrOrganizationScope)
	change("lead", Change{Operation: "department.lead.set", DepartmentID: "child", UserID: "lead", Active: &yes}, ErrOrganizationScope)
	members, err := ListOrganizationGroupMembers(ctx, db, "lead", "department", "child", "", now, false)
	if err != nil || len(members) != 1 || !members[0].Lead {
		t.Fatalf("descendant roster: %v %v", members, err)
	}
	change("exec", Change{Operation: "department.lead.set", DepartmentID: "child", UserID: "staff", Active: &no}, nil)
	change("exec", Change{Operation: "department.lead.set", DepartmentID: "root", UserID: "lead", Active: &no}, nil)
	change("lead", Change{Operation: "department.rename", DepartmentID: "child", Name: "Forbidden"}, ErrOrganizationScope)
	change("exec", Change{Operation: "department.set", ID: "root", Name: "Engineering", Active: &no}, nil)
	var active bool
	if err = db.QueryRow(`SELECT active FROM enterprise_departments WHERE id='child'`).Scan(&active); err != nil || active {
		t.Fatalf("child remained active: %v %v", active, err)
	}
}

func TestAuditFailureRollsBackDirectoryChange(t *testing.T) {
	db := organizationDB(t)
	_, err := db.Exec(`CREATE TRIGGER reject_audit BEFORE INSERT ON enterprise_access_audit BEGIN SELECT RAISE(ABORT,'audit unavailable'); END;`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ApplyOrganizationChange(context.Background(), db, "admin", Change{Operation: "department.rename", DepartmentID: "root", Name: "Not committed", Reason: "test"}, time.Unix(100, 0), true)
	if err == nil {
		t.Fatal("expected audit failure")
	}
	var name string
	var revision int
	db.QueryRow(`SELECT name FROM enterprise_departments WHERE id='root'`).Scan(&name)
	db.QueryRow(`SELECT revision FROM enterprise_profile`).Scan(&revision)
	if name != "Engineering" || revision != 0 {
		t.Fatalf("mutation escaped rollback: %q revision=%d", name, revision)
	}
}
