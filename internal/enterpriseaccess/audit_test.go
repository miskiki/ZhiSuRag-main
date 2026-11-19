//go:build cgo

package enterpriseaccess

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestScopedAuditAndSnapshots(t *testing.T) {
	db := organizationDB(t)
	ctx := context.Background()
	now := time.Unix(100, 0)
	yes := true
	for _, c := range []Change{
		{Operation: "department.rename", DepartmentID: "root", Name: "Engineering v2", Reason: "department rename"},
		{Operation: "department.rename", DepartmentID: "external", Name: "Other v2", Reason: "private outside reason"},
		{Operation: "department.member.set", DepartmentID: "root", UserID: "staff", Active: &yes, Reason: "private staffing reason"},
	} {
		if _, e := ApplyOrganizationChange(ctx, db, "admin", c, now, true); e != nil {
			t.Fatal(e)
		}
	}
	page, err := ListOrganizationAudit(ctx, db, "lead", AuditQuery{}, now, false)
	if err != nil || len(page.Records) != 2 {
		t.Fatalf("scoped records %v %v", page, err)
	}
	b, _ := json.Marshal(page)
	if strings.Contains(string(b), "private outside reason") {
		t.Fatal("outside audit leaked")
	}
	if len(page.Records[1].Before) == 0 || len(page.Records[1].After) == 0 {
		t.Fatal("missing snapshots")
	}
	own, err := ListOrganizationAudit(ctx, db, "staff", AuditQuery{}, now, false)
	if err != nil || len(own.Records) != 1 || own.Records[0].Reason != "" {
		t.Fatalf("personal record/reason scope: %+v %v", own, err)
	}
	all, err := ListOrganizationAudit(ctx, db, "exec", AuditQuery{}, now, false)
	if err != nil || len(all.Records) != 3 {
		t.Fatalf("executive records: %+v %v", all, err)
	}
	_, err = db.Exec(`UPDATE enterprise_department_people SET is_lead=FALSE WHERE user_id='lead'`)
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := ListOrganizationAudit(ctx, db, "lead", AuditQuery{}, now, false)
	if err != nil || len(revoked.Records) != 0 {
		t.Fatalf("revoked scope retained: %+v %v", revoked, err)
	}
}

func TestAuditPaginationAndPersonalReasonBoundary(t *testing.T) {
	db := organizationDB(t)
	ctx := context.Background()
	now := time.Unix(100, 0)
	details := `{"operation":"department.rename","department_id":"external","reason":"outside"}`
	for n := 1; n <= 205; n++ {
		if _, e := db.Exec(`INSERT INTO enterprise_access_audit(revision,actor_id,operation,details,occurred_at) VALUES($1,'admin','department.rename',$2,100)`, n, details); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := db.Exec(`INSERT INTO enterprise_access_audit VALUES(206,'admin','department.member.set','{"operation":"department.member.set","department_id":"external","user_id":"lead","reason":"sensitive outside reason"}',100)`); e != nil {
		t.Fatal(e)
	}
	page, e := ListOrganizationAudit(ctx, db, "lead", AuditQuery{}, now, false)
	if e != nil || len(page.Records) != 1 || page.Records[0].Reason != "" || page.Next == "" {
		t.Fatalf("personal reason/page: %+v %v", page, e)
	}
	all, e := ListOrganizationAudit(ctx, db, "exec", AuditQuery{}, now, false)
	if e != nil || len(all.Records) != 50 || all.Next == "" {
		t.Fatalf("pagination: %+v %v", all, e)
	}
}
