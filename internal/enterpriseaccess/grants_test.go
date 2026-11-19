//go:build cgo

package enterpriseaccess

import (
	"context"
	"database/sql"
	"os"
	"reflect"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func TestWorkspaceGrantSources(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	exec := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
CREATE TABLE tenants (id INTEGER PRIMARY KEY, status TEXT DEFAULT 'active', deleted_at TEXT);
CREATE TABLE users (id VARCHAR(36) PRIMARY KEY, is_active BOOLEAN DEFAULT TRUE, deleted_at TEXT);
INSERT INTO tenants (id) VALUES (1), (2);
INSERT INTO users (id) VALUES ('alice'), ('guest'), ('manager');
`)
	migrate := func(suffix string) {
		t.Helper()
		migration, err := os.ReadFile("../../migrations/sqlite/000015_enterprise_access." + suffix + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		exec(string(migration))
	}
	migrate("up")
	exec(`
INSERT INTO enterprise_people VALUES ('alice', TRUE, FALSE), ('guest', TRUE, TRUE);
INSERT INTO enterprise_departments (id, name) VALUES ('engineering', 'Engineering');
INSERT INTO enterprise_departments (id, parent_id, name) VALUES ('platform', 'engineering', 'Platform');
INSERT INTO enterprise_department_people VALUES ('platform', 'alice', TRUE);
INSERT INTO enterprise_projects VALUES ('delivery', 'Delivery', TRUE, 100, 300);
INSERT INTO enterprise_project_people VALUES ('delivery', 'alice', 200), ('delivery', 'guest', NULL);
INSERT INTO enterprise_workspace_grants
    (id, workspace_id, user_id, department_id, project_id, all_employees, include_subdepartments, action, granted_by, starts_at, expires_at)
VALUES
    ('direct', 1, 'alice', NULL, NULL, FALSE, FALSE, 'kb.read', 'manager', 100, 190),
    ('department', 1, NULL, 'engineering', NULL, FALSE, TRUE, 'kb.read', 'manager', 100, NULL),
    ('direct_department', 1, NULL, 'engineering', NULL, FALSE, FALSE, 'kb.read', 'manager', 100, NULL),
    ('project', 1, NULL, NULL, 'delivery', FALSE, FALSE, 'kb.read', 'manager', 100, NULL),
    ('public', 1, NULL, NULL, NULL, TRUE, FALSE, 'kb.read', 'manager', 100, NULL);
`)
	check := func(person string, workspace uint64, action Action, at int64, want ...string) {
		t.Helper()
		sources, err := LookupWorkspaceGrants(context.Background(), db, person, workspace, action, time.Unix(at, 0))
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, source := range sources {
			ids = append(ids, source.GrantID)
		}
		if !reflect.DeepEqual(ids, want) {
			t.Fatalf("grant IDs for %s at %d = %v, want %v", person, at, ids, want)
		}
	}
	check("alice", 1, ReadKnowledge, 100, "department", "direct", "project", "public")
	check("alice", 1, ReadKnowledge, 190, "department", "project", "public")
	check("alice", 1, ReadKnowledge, 200, "department", "public")
	check("guest", 1, ReadKnowledge, 100, "project")
	check("guest", 1, ReadKnowledge, 300)
	check("alice", 2, ReadKnowledge, 100)
	check("alice", 1, DownloadFile, 100)
	exec("UPDATE enterprise_workspace_grants SET revoked_at = 120 WHERE id = 'public'")
	check("alice", 1, ReadKnowledge, 120, "department", "direct", "project")
	exec("DELETE FROM enterprise_department_people WHERE user_id = 'alice'")
	check("alice", 1, ReadKnowledge, 120, "direct", "project")
	exec("UPDATE enterprise_people SET active = FALSE WHERE user_id = 'alice'")
	check("alice", 1, ReadKnowledge, 120)
	exec("UPDATE tenants SET status = 'inactive' WHERE id = 1")
	check("guest", 1, ReadKnowledge, 120)
	migrate("down")
	migrate("up")
}
