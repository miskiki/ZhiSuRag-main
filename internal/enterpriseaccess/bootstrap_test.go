//go:build cgo

package enterpriseaccess

import (
	"context"
	"testing"
)

func TestDirectoryBootstrapPreservesAppointmentsAndDisabledEmployees(t *testing.T) {
	db := organizationDB(t)
	if _, err := db.Exec(`INSERT INTO users(id,username) VALUES('new','New employee'); UPDATE enterprise_people SET active=FALSE WHERE user_id='staff'`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := InitializeDirectory(context.Background(), db); err != nil {
			t.Fatal(err)
		}
	}
	var active bool
	var executives int
	if err := db.QueryRow(`SELECT active FROM enterprise_people WHERE user_id='new'`).Scan(&active); err != nil || !active {
		t.Fatalf("new employee: %v %v", active, err)
	}
	if err := db.QueryRow(`SELECT active FROM enterprise_people WHERE user_id='staff'`).Scan(&active); err != nil || active {
		t.Fatalf("disabled employee: %v %v", active, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM enterprise_executives`).Scan(&executives); err != nil || executives != 1 {
		t.Fatalf("management appointments changed: %d %v", executives, err)
	}
}

func TestEnterpriseExplicitOptIn(t *testing.T) {
	t.Setenv("ZHISHU_ENTERPRISE_ENABLED", "")
	t.Setenv("WEKNORA_ENTERPRISE_ACCESS_LAB", "")
	if Enabled() {
		t.Fatal("unexpected default enablement")
	}
	t.Setenv("ZHISHU_ENTERPRISE_ENABLED", "true")
	if !Enabled() {
		t.Fatal("production flag ignored")
	}
}
