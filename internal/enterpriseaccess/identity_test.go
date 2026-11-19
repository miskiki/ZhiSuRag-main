//go:build cgo

package enterpriseaccess

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestIdentityLabelsFollowLiveAppointments(t *testing.T) {
	db := organizationDB(t)
	ctx := context.Background()
	now := time.Unix(100, 0)
	if _, e := db.Exec(`INSERT INTO users(id,username) VALUES('newhire','New hire')`); e != nil {
		t.Fatal(e)
	}
	self, err := GetOwnIdentity(ctx, db, "lead", now)
	if err != nil {
		t.Fatal(err)
	}
	selfJSON, _ := json.Marshal(self)
	if !strings.Contains(string(selfJSON), "Engineering负责人") {
		t.Fatalf("own identity missing: %s", selfJSON)
	}
	people, err := ListOrganizationPeople(ctx, db, "exec", "", now, false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(people)
	if !strings.Contains(string(b), "newhire") {
		t.Fatal("registered ordinary employee missing from executive directory")
	}
	if !strings.Contains(string(b), "Engineering负责人") || !strings.Contains(string(b), "企业高管") {
		t.Fatalf("missing identity labels: %s", b)
	}
	_, err = db.Exec(`UPDATE enterprise_department_people SET is_lead=FALSE WHERE user_id='lead'`)
	if err != nil {
		t.Fatal(err)
	}
	people, err = ListOrganizationPeople(ctx, db, "exec", "", now, false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(people)
	if strings.Contains(string(b), "Engineering负责人") {
		t.Fatal("revoked identity label retained")
	}
}
