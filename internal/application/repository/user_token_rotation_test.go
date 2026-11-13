package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestSaveTokenPairRotatesAtomically(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	checkTokenRotation(t, db)
}

func checkTokenRotation(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.AutoMigrate(&types.AuthToken{}))
	require.NoError(t, db.Create(&types.Tenant{ID: 7, Name: "fixture"}).Error)
	require.NoError(t, db.Create(&types.User{TenantID: 7, ID: "user", Email: "fixture@example.invalid", Username: "fixture", PasswordHash: "fixture"}).Error)

	repo := NewAuthTokenRepository(db)
	ctx := context.Background()
	expires := time.Now().Add(time.Hour)
	token := func(id, kind string) *types.AuthToken {
		return &types.AuthToken{ID: id, UserID: "user", Token: id, TokenType: kind, ExpiresAt: expires}
	}
	old := token("old-refresh", "refresh_token")
	require.NoError(t, repo.SaveTokenPair(ctx, token("old-access", "access_token"), old, ""))

	// A duplicate primary key forces the insert to fail after consumption.
	require.Error(t, repo.SaveTokenPair(ctx, token("old-access", "access_token"), token("failed-refresh", "refresh_token"), old.ID))
	stored, err := repo.GetTokenByValue(ctx, old.Token)
	require.NoError(t, err)
	require.False(t, stored.IsRevoked)
	_, err = repo.GetTokenByValue(ctx, "failed-refresh")
	require.ErrorIs(t, err, ErrTokenNotFound)

	results := make(chan error, 2)
	for _, suffix := range []string{"one", "two"} {
		go func() {
			results <- repo.SaveTokenPair(ctx, token("access-"+suffix, "access_token"), token("refresh-"+suffix, "refresh_token"), old.ID)
		}()
	}
	first, second := <-results, <-results
	if first == nil {
		require.ErrorIs(t, second, ErrTokenNotFound)
	} else {
		require.ErrorIs(t, first, ErrTokenNotFound)
		require.NoError(t, second)
	}
	stored, err = repo.GetTokenByValue(ctx, old.Token)
	require.NoError(t, err)
	require.True(t, stored.IsRevoked)
	tokens, err := repo.GetTokensByUserID(ctx, old.UserID)
	require.NoError(t, err)
	require.Len(t, tokens, 4)
}
