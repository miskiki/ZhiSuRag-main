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
	if err := db.AutoMigrate(&types.User{}); err != nil {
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
