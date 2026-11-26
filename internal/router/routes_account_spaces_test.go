package router

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestAccountSpaceWorkflowPostgres(t *testing.T) {
	dsn := os.Getenv("ENTERPRISE_ACCEPTANCE_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("PostgreSQL acceptance DSN not supplied")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("account_space_test_%d", time.Now().UnixNano())
	_, err = db.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	defer db.Exec("DROP SCHEMA " + schema + " CASCADE")
	_, err = db.Exec("SET search_path TO " + schema)
	require.NoError(t, err)
	_, err = db.Exec(`
		CREATE TABLE users(id VARCHAR(36) PRIMARY KEY,tenant_id INTEGER NOT NULL,username TEXT NOT NULL,email TEXT NOT NULL,is_system_admin BOOLEAN DEFAULT FALSE,is_active BOOLEAN DEFAULT TRUE,deleted_at TIMESTAMPTZ);
		CREATE TABLE tenants(id INTEGER PRIMARY KEY,status TEXT DEFAULT 'active',deleted_at TIMESTAMPTZ);
		CREATE TABLE tenant_members(user_id VARCHAR(36),tenant_id INTEGER,role TEXT DEFAULT 'viewer',status TEXT DEFAULT 'active',deleted_at TIMESTAMPTZ);
		CREATE TABLE organizations(id VARCHAR(36) PRIMARY KEY,name TEXT,description TEXT,owner_id VARCHAR(36),owner_tenant_id INTEGER,searchable BOOLEAN,require_approval BOOLEAN,member_limit INTEGER,deleted_at TIMESTAMPTZ,updated_at TIMESTAMPTZ);
		CREATE TABLE organization_tenant_members(organization_id VARCHAR(36),tenant_id INTEGER,role TEXT);
		INSERT INTO organizations(id,name,owner_id,owner_tenant_id) VALUES ('legacy','Existing space','lead',1);
		INSERT INTO organization_tenant_members VALUES ('legacy',1,'admin');
		INSERT INTO tenants(id) VALUES(1);
		INSERT INTO users(id,tenant_id,username,email) VALUES ('lead',1,'Lead','lead@example.test'),('alice',1,'Alice','alice@example.test'),('bob',1,'Bob','bob@example.test');
		INSERT INTO tenant_members(user_id,tenant_id) SELECT id,tenant_id FROM users;`)
	require.NoError(t, err)
	for _, file := range []string{"000090_enterprise_access", "000091_enterprise_appointments", "000092_organization_account_members"} {
		b, err := os.ReadFile("../../migrations/versioned/" + file + ".up.sql")
		require.NoError(t, err)
		_, err = db.Exec(string(b))
		require.NoError(t, err)
	}
	require.NoError(t, enterpriseaccess.InitializeDirectory(context.Background(), db))
	ctx := context.Background()
	now := time.Now()
	yes := true
	for _, change := range []enterpriseaccess.Change{
		{Operation: "department.set", ID: "engineering", Name: "Engineering", Active: &yes, Reason: "Test"},
		{Operation: "department.lead.set", DepartmentID: "engineering", UserID: "lead", Active: &yes, Reason: "Test"},
		{Operation: "department.member.set", DepartmentID: "engineering", UserID: "alice", Active: &yes, Reason: "Test"},
	} {
		_, err := enterpriseaccess.ApplyOrganizationChange(ctx, db, "lead", change, now, true)
		require.NoError(t, err)
	}
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		user := c.GetHeader("X-User")
		ctx := context.WithValue(c.Request.Context(), types.UserIDContextKey, user)
		ctx = context.WithValue(ctx, types.TenantIDContextKey, uint64(1))
		tenantRole := types.TenantRoleViewer
		if c.GetHeader("X-User") == "lead-admin" {
			ctx = context.WithValue(ctx, types.UserIDContextKey, "lead")
			tenantRole = types.TenantRoleAdmin
		}
		ctx = context.WithValue(ctx, types.TenantRoleContextKey, tenantRole)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	registerAccountSpaceRoutes(engine.Group(""), db, &rbacGuards{})
	call := func(method, suffix, user, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/enterprise/account-spaces"+suffix, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User", user)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, req)
		require.Equal(t, want, response.Code, response.Body.String())
		return response
	}
	create := `{"name":"Engineering","searchable":true}`
	call("POST", "", "bob", create, 403)
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(call("POST", "", "lead", create, 201).Body.Bytes(), &created))
	require.NotEmpty(t, created.ID)
	id := "/" + created.ID
	call("GET", id+"/employees", "bob", "", 403)
	department := call("GET", id+"/employees?scope=department", "lead", "", 200)
	require.Contains(t, department.Body.String(), "alice@example.test")
	require.NotContains(t, department.Body.String(), "bob@example.test")
	require.Contains(t, call("GET", id+"/employees?scope=company&q=bob", "lead", "", 200).Body.String(), "bob@example.test")
	call("GET", "/legacy/employees", "lead", "", 403)
	call("GET", "/legacy/employees", "lead-admin", "", 200)
	call("PUT", "/legacy/members", "lead-admin", `{"employee_id":"bob","role":"admin"}`, 403)
	call("PUT", "/legacy/members", "lead-admin", `{"employee_id":"bob","role":"viewer"}`, 200)
	call("PUT", "/legacy/members", "lead-admin", `{"email":"bob@example.test","role":"editor"}`, 409)
	require.Contains(t, call("GET", "/legacy/members", "lead-admin", "", 200).Body.String(), `"role":"viewer"`)
	var legacyAccounts int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM organization_account_members WHERE organization_id='legacy' AND user_id='bob'`).Scan(&legacyAccounts))
	require.Equal(t, 1, legacyAccounts)
	settings := `{"name":"Engineering renamed","description":"Private documents","searchable":false}`
	call("PUT", id, "bob", settings, 403)
	call("PUT", id, "lead", settings, 200)
	require.Contains(t, call("GET", "", "lead", "", 200).Body.String(), "Engineering renamed")
	require.NotContains(t, call("GET", "", "bob", "", 200).Body.String(), "Engineering renamed")
	call("POST", id+"/applications", "alice", `{"message":"Read team documents"}`, 403)
	call("PUT", id, "lead", `{"name":"Engineering renamed","description":"Team documents","searchable":true}`, 200)
	call("GET", id+"/members", "bob", "", 403)
	call("POST", id+"/applications", "alice", `{"message":"Read team documents"}`, 200)
	require.Contains(t, call("GET", id+"/members", "lead", "", 200).Body.String(), `"workspace_role":"viewer"`)
	require.Contains(t, call("GET", "", "alice", "", 200).Body.String(), `"status":"pending"`)
	payload := `{"user_id":"alice","tenant_id":1,"approve":true,"role":"viewer"}`
	call("PUT", id+"/applications", "bob", payload, 403)
	call("PUT", id+"/applications", "lead", payload, 200)
	call("PUT", id+"/applications", "lead", payload, 409)
	require.Contains(t, call("GET", "", "alice", "", 200).Body.String(), `"role":"viewer"`)
	require.Contains(t, call("GET", "", "bob", "", 200).Body.String(), `"role":""`)
	call("PUT", id+"/members", "lead", `{"email":"BOB@example.test","role":"editor"}`, 200)
	require.Contains(t, call("GET", "", "bob", "", 200).Body.String(), `"role":"editor"`)
	call("PUT", id+"/members", "lead", `{"user_id":"bob","role":"viewer","tenant_id":1}`, 200)
	call("DELETE", id+"/members/bob/1", "lead", "", 200)
	require.Contains(t, call("GET", "", "bob", "", 200).Body.String(), `"role":""`)
}
