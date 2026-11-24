package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestDelegatedAccountAdministration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(db.AutoMigrate(&types.User{}, &types.AuthToken{}))
	check(db.Exec("CREATE TABLE tenant_members (user_id TEXT, tenant_id INTEGER, role TEXT, status TEXT, deleted_at DATETIME)").Error)
	check(db.Exec("CREATE TABLE enterprise_executives (user_id TEXT)").Error)
	check(db.Exec("CREATE TABLE enterprise_department_people (user_id TEXT, is_lead BOOLEAN)").Error)
	check(db.Exec("CREATE TABLE enterprise_project_people (user_id TEXT, is_lead BOOLEAN)").Error)

	oidcOnly := true
	for _, user := range []types.User{
		{ID: "ordinary"},
		{ID: "account-admin", IsAccountAdmin: true},
		{ID: "super-admin", IsSystemAdmin: true},
		{ID: "cross-workspace", CanAccessAllTenants: true},
		{ID: "workspace-admin"},
		{ID: "department-lead"},
		{ID: "oidc", Preferences: types.UserPreferences{OidcOnlyLogin: &oidcOnly}},
	} {
		user.Email, user.Username, user.PasswordHash = user.ID+"@example.com", user.ID, "old"
		check(db.Create(&user).Error)
	}
	check(db.Exec("INSERT INTO tenant_members VALUES ('workspace-admin', 2, 'admin', 'active', NULL)").Error)
	check(db.Exec("INSERT INTO enterprise_department_people VALUES ('department-lead', TRUE)").Error)
	check(db.Create(&types.AuthToken{ID: "token", UserID: "ordinary", Token: "token", ExpiresAt: time.Now().Add(time.Hour)}).Error)

	ctx := context.Background()
	repo := &userRepository{db: db}
	now := time.Now()
	check(repo.RecordAccountActivity(ctx, "ordinary", now))
	check(repo.RecordAccountActivity(ctx, "account-admin", now.Add(-10*time.Minute)))
	overview, err := repo.AccountOverview(ctx, now.Add(-5*time.Minute))
	check(err)
	if overview.Total != 7 || overview.Enabled != 7 || overview.RecentlyActive != 1 {
		t.Fatalf("unexpected account overview: %+v", overview)
	}

	for _, id := range []string{"account-admin", "super-admin", "cross-workspace", "workspace-admin", "department-lead", "oidc"} {
		changed, err := repo.ResetDelegatedAccountPassword(ctx, id, "new", true)
		check(err)
		if changed {
			t.Errorf("delegated reset changed protected account %s", id)
		}
	}
	changed, err := repo.ResetDelegatedAccountPassword(ctx, "ordinary", "new", true)
	check(err)
	var token types.AuthToken
	check(db.First(&token, "id = ?", "token").Error)
	ordinary, err := repo.GetUserByID(ctx, "ordinary")
	check(err)
	if !changed || !token.IsRevoked || ordinary.PasswordHash != "new" || ordinary.LastAccountActivityAt != nil {
		t.Fatal("ordinary reset must update the password, clear activity and revoke sessions")
	}

	check(repo.SetAccountAdmin(ctx, "ordinary", true))
	check(repo.UpdateUser(ctx, ordinary))
	reloaded, err := repo.GetUserByID(ctx, "ordinary")
	check(err)
	if !reloaded.IsAccountAdmin {
		t.Fatal("ordinary profile writes must preserve delegated account administration")
	}
	check(repo.SetAccountAdmin(ctx, "ordinary", false))
	reloaded, err = repo.GetUserByID(ctx, "ordinary")
	check(err)
	if reloaded.IsAccountAdmin {
		t.Fatal("account administration was not revoked")
	}
}
