package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestUpdateMyUsernamePersistenceAndValidation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:username_test?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&types.User{}, &types.Tenant{}, &types.TenantMember{}); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewUserRepository(db)
	ctx := context.Background()
	for _, user := range []*types.User{
		{ID: "user1", Username: "旧名字", Email: "a@example.com", PasswordHash: "hash", TenantID: 42, IsSystemAdmin: true},
		{ID: "user2", Username: "已存在", Email: "b@example.com", PasswordHash: "other", TenantID: 42},
	} {
		if err := repo.CreateUser(ctx, user); err != nil {
			t.Fatal(err)
		}
	}
	svc := &userService{userRepo: repo}
	if _, err := svc.UpdateMyUsername(ctx, "user1", "已存在"); !errors.Is(err, ErrUserUsernameExists) {
		t.Fatalf("duplicate: %v", err)
	}
	for _, name := range []string{"a", "invalid name", "<>"} {
		if _, err := svc.UpdateMyUsername(ctx, "user1", name); !errors.Is(err, ErrInvalidUsername) {
			t.Fatalf("invalid %q: %v", name, err)
		}
	}
	updated, err := svc.UpdateMyUsername(ctx, "user1", " 新名字 ")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Username != "新名字" || updated.TenantID != 42 || updated.Email != "a@example.com" || !updated.IsSystemAdmin || updated.PasswordHash != "hash" {
		t.Fatalf("unexpected updated user: %+v", updated)
	}
	// Both self and directory queries must read the stored name, not a snapshot.
	stored, err := repo.GetUserByID(ctx, "user1")
	if err != nil || stored.Username != "新名字" {
		t.Fatalf("persisted user: %+v, %v", stored, err)
	}
	users, err := repo.ListUsers(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, u := range users {
		if u.ID == "user1" && u.Username == "新名字" {
			found = true
		}
	}
	if !found {
		t.Fatal("updated username missing from user directory")
	}
	other, err := repo.GetUserByID(ctx, "user2")
	if err != nil || other.Username != "已存在" {
		t.Fatalf("other user changed: %+v %v", other, err)
	}
}

func TestUsernameChangeKeepsPersonalWorkspaceNameInSync(t *testing.T) {
	for _, tc := range []struct {
		label, name, description, role, marker string
		anotherMember, wantSync                bool
	}{
		{"legacy default", "旧名字的空间", "Default workspace", "owner", "", false, true},
		{"legacy English default", "旧名字's Workspace", "Default workspace", "owner", "", false, true},
		{"custom English name", "旧名字's Workspace", "Team notes", "owner", "", false, false},
		{"legacy personal space renamed to match account", "旧名字", "Default workspace", "owner", "", false, true},
		{"new default with edited description", "旧名字的空间", "My notes", "owner", "self", false, true},
		{"custom name", "研发笔记", "Default workspace", "owner", "self", false, false},
		{"joined", "旧名字的空间", "Default workspace", "contributor", "", false, false},
		{"shared", "旧名字的空间", "Default workspace", "owner", "self", true, false},
		{"manual", "旧名字的空间", "Shared team workspace", "owner", "", false, false},
		{"another account's workspace", "旧名字的空间", "Default workspace", "owner", "other", false, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(db.AutoMigrate(&types.User{}, &types.Tenant{}, &types.TenantMember{}))
			tenant := &types.Tenant{Name: tc.name, Description: tc.description, PersonalWorkspaceOwnerID: tc.marker}
			must(db.Create(tenant).Error)
			repo := repository.NewUserRepository(db)
			ctx := context.Background()
			must(repo.CreateUser(ctx, &types.User{ID: "self", TenantID: tenant.ID, Username: "旧名字", Email: "self@example.com", PasswordHash: "hash"}))
			must(db.Create(&types.TenantMember{UserID: "self", TenantID: tenant.ID, Role: types.TenantRole(tc.role), Status: "active"}).Error)
			if tc.anotherMember {
				must(db.Create(&types.TenantMember{UserID: "other", TenantID: tenant.ID, Role: "viewer", Status: "active"}).Error)
			}
			svc := &userService{userRepo: repo}
			updated, err := svc.UpdateMyUsername(ctx, "self", "新名字")
			must(err)
			if updated.Username != "新名字" {
				t.Fatalf("username = %q", updated.Username)
			}
			must(db.First(tenant, tenant.ID).Error)
			want := tc.name
			if tc.wantSync {
				want = "新名字的空间"
				if tc.name == "旧名字" || tc.name == "旧名字's Workspace" {
					want = "新名字"
				}
				if updated.Workspace == nil || updated.Workspace.ID != tenant.ID || updated.Workspace.Name != want {
					t.Fatalf("missing workspace response: %+v", updated.Workspace)
				}
			} else if updated.Workspace != nil {
				t.Fatalf("unexpected workspace response: %+v", updated.Workspace)
			}
			if tenant.Name != want {
				t.Fatalf("workspace = %q, want %q", tenant.Name, want)
			}
		})
	}
}
