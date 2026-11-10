//go:build cgo

package router

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/mattn/go-sqlite3"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/types"
)

func TestEnterpriseWorkspaceGrantHTTPFlow(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema, err := os.ReadFile("../../migrations/sqlite/000015_enterprise_access.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
CREATE TABLE tenants (id INTEGER PRIMARY KEY, status TEXT DEFAULT 'active', deleted_at TEXT);
CREATE TABLE users (id VARCHAR(36) PRIMARY KEY, username TEXT NOT NULL, email TEXT NOT NULL DEFAULT '', is_system_admin BOOLEAN DEFAULT FALSE, is_active BOOLEAN DEFAULT TRUE, deleted_at TEXT);
INSERT INTO tenants (id) VALUES (1), (2);
INSERT INTO users (id, username) VALUES ('admin', 'Administrator'), ('alice', 'Alice');
UPDATE users SET email = 'alice@example.test' WHERE id = 'alice';
` + string(schema)); err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	registerEnterpriseAccessRoutes(engine.Group("/api/v1"), db, &rbacGuards{cfg: &config.Config{}})
	ctx := context.WithValue(context.Background(), types.UserIDContextKey, "admin")
	ctx = context.WithValue(ctx, types.SystemAdminContextKey, true)
	request := func(method, path, body string, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/enterprise/access"+path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d, want %d, response %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	post := func(body string, want int) { request(http.MethodPost, "/changes", body, want) }
	post(`{"operation":"profile.set","name":"Example","reason":"setup"}`, http.StatusOK)
	post(`{"operation":"person.set","user_id":"alice","active":true,"reason":"onboarding"}`, http.StatusOK)
	if body := request(http.MethodGet, "/subjects?kind=person&q=Alice", "", http.StatusOK); !strings.Contains(string(body), `"id":"alice"`) {
		t.Fatalf("missing subject: %s", body)
	}
	if body := request(http.MethodGet, "/subjects?kind=person&q=example.test", "", http.StatusOK); !strings.Contains(string(body), `"email":"alice@example.test"`) {
		t.Fatalf("account email not found: %s", body)
	}
	post(`{"operation":"grant.add","workspace_id":1,"user_id":"alice","action":"kb.read","reason":"review"}`, http.StatusOK)
	var page struct{ Grants []struct{ ID string } }
	if err := json.Unmarshal(request(http.MethodGet, "/grants?workspace_id=1", "", http.StatusOK), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Grants) != 1 || page.Grants[0].ID == "" {
		t.Fatalf("missing generated grant: %+v", page)
	}
	sourcePath := "/sources?workspace_id=1&user_id=alice&action=kb.read"
	if body := request(http.MethodGet, sourcePath, "", http.StatusOK); !strings.Contains(string(body), page.Grants[0].ID) {
		t.Fatalf("missing effective source: %s", body)
	}
	post(`{"operation":"grant.revoke","id":"`+page.Grants[0].ID+`","workspace_id":2,"reason":"end review"}`, http.StatusBadRequest)
	post(`{"operation":"grant.revoke","id":"`+page.Grants[0].ID+`","workspace_id":1,"reason":"end review"}`, http.StatusOK)
	if body := request(http.MethodGet, sourcePath, "", http.StatusOK); string(body) != `{"sources":[]}` {
		t.Fatalf("unexpected sources after revocation: %s", body)
	}
	appointments, err := os.ReadFile("../../migrations/sqlite/000016_enterprise_appointments.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(appointments) + `
INSERT INTO users (id, username) VALUES ('exec', 'Executive'), ('bob', 'Bob'), ('other', 'Other');
`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"exec", "bob", "other"} {
		post(`{"operation":"person.set","user_id":"`+id+`","active":true,"reason":"onboarding"}`, http.StatusOK)
	}
	org := func(actor, method, path, body string, want int) string {
		t.Helper()
		requestCtx := context.WithValue(ctx, types.UserIDContextKey, actor)
		requestCtx = context.WithValue(requestCtx, types.SystemAdminContextKey, actor == "admin")
		req := httptest.NewRequest(method, "/api/v1/enterprise/organization"+path, strings.NewReader(body)).WithContext(requestCtx)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", actor, path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.String()
	}
	appoint := `{"operation":"executive.set","user_id":"exec","active":true,"reason":"appointment"}`
	org("alice", http.MethodPost, "/changes", appoint, http.StatusForbidden)
	org("admin", http.MethodPost, "/changes", appoint, http.StatusOK)
	org("exec", http.MethodPost, "/changes", `{"operation":"department.set","id":"rnd","name":"R&D","active":true,"reason":"setup"}`, http.StatusOK)
	org("exec", http.MethodPost, "/changes", `{"operation":"department.member.set","department_id":"rnd","user_id":"alice","active":true,"reason":"setup"}`, http.StatusOK)
	lead := `{"operation":"department.lead.set","department_id":"rnd","user_id":"alice","active":true,"reason":"appointment"}`
	org("exec", http.MethodPost, "/changes", lead, http.StatusOK)
	org("alice", http.MethodPost, "/changes", `{"operation":"department.member.set","department_id":"rnd","user_id":"bob","active":true,"reason":"setup"}`, http.StatusOK)
	if roster := org("alice", http.MethodGet, "/groups/department/rnd/members", "", http.StatusOK); !strings.Contains(roster, `"lead":true`) || !strings.Contains(roster, `"id":"bob"`) {
		t.Fatalf("incorrect department roster: %s", roster)
	}
	org("bob", http.MethodGet, "/groups/department/rnd/members", "", http.StatusForbidden)
	org("alice", http.MethodPost, "/changes", `{"operation":"department.member.set","department_id":"other","user_id":"other","active":true,"reason":"outside scope"}`, http.StatusForbidden)
	if list := org("alice", http.MethodGet, "/people", "", http.StatusOK); !strings.Contains(list, `"id":"bob"`) || strings.Contains(list, `"id":"other"`) {
		t.Fatalf("incorrect leader scope: %s", list)
	}
	if list := org("exec", http.MethodGet, "/people", "", http.StatusOK); !strings.Contains(list, `"id":"other"`) {
		t.Fatalf("incorrect executive scope: %s", list)
	}
	org("exec", http.MethodPost, "/changes", strings.Replace(lead, "true", "false", 1), http.StatusOK)
	if list := org("alice", http.MethodGet, "/people", "", http.StatusOK); strings.Contains(list, `"id":"bob"`) {
		t.Fatalf("revoked appointment still visible: %s", list)
	}
	org("exec", http.MethodPost, "/changes", `{"operation":"project.set","id":"review","name":"Review","active":true,"reason":"setup"}`, http.StatusOK)
	org("exec", http.MethodPost, "/changes", `{"operation":"project.member.set","project_id":"review","user_id":"alice","active":true,"reason":"setup"}`, http.StatusOK)
	org("exec", http.MethodPost, "/changes", `{"operation":"project.lead.set","project_id":"review","user_id":"alice","active":true,"reason":"appointment"}`, http.StatusOK)
	org("alice", http.MethodPost, "/changes", `{"operation":"project.member.set","project_id":"review","user_id":"other","active":true,"reason":"setup"}`, http.StatusOK)
	if list := org("alice", http.MethodGet, "/people", "", http.StatusOK); !strings.Contains(list, `"id":"other"`) || strings.Contains(list, `"id":"bob"`) {
		t.Fatalf("incorrect project leader scope: %s", list)
	}

	// Use the same SQLite grant resolver as the lab gate.
	share := &downloadKBShareStub{permission: types.OrgRoleEditor, source: 2}
	engine.Use(enterpriseAccessShadow(enterpriseaccess.LookupWorkspaceGrants, db,
		func(context.Context, enterpriseShadowEvent) {}, enterpriseShadowOptions{shares: share, fileTrialWorkspace: 1}))
	engine.GET("/api/v1/knowledge/:id/download", func(c *gin.Context) {
		gate := enterpriseaccess.FileTrialFromContext(c.Request.Context())
		if gate != nil {
			allowed, err := gate(c.Request.Context(), enterpriseaccess.KnowledgeSource{WorkspaceID: 2, KnowledgeBaseID: "shared-kb"})
			if err != nil || !allowed {
				c.Status(http.StatusForbidden)
				return
			}
		}
		c.String(http.StatusOK, "download")
	})
	employee := context.WithValue(context.Background(), types.UserIDContextKey, "alice")
	employee = context.WithValue(employee, types.TenantRoleContextKey, types.TenantRoleContributor)
	download := func(workspace uint64, want int) {
		t.Helper()
		ctx := context.WithValue(employee, types.TenantIDContextKey, workspace)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/knowledge/shared/download", nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("trial workspace %d: got %d, want %d", workspace, rec.Code, want)
		}
	}
	post(`{"operation":"grant.add","id":"download","workspace_id":1,"user_id":"alice","action":"file.download","reason":"review"}`, http.StatusOK)
	download(1, http.StatusOK)
	share.permission = types.OrgRoleViewer
	download(1, http.StatusForbidden)
	share.permission = types.OrgRoleEditor
	post(`{"operation":"grant.revoke","id":"download","workspace_id":1,"reason":"end review"}`, http.StatusOK)
	download(1, http.StatusForbidden)
	download(2, http.StatusOK)
}
