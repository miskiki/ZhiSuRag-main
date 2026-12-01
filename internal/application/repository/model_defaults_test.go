package repository

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestSetPlatformModelDefaultIsGlobalAndPreservesWorkspaceDefault(t *testing.T) {
	ctx := context.Background()
	db := setupModelUsageTestDB(t)
	require.NoError(t, db.AutoMigrate(&types.Model{}))
	repo := NewModelRepository(db)
	for _, kind := range []types.ModelType{types.ModelTypeKnowledgeQA, types.ModelTypeEmbedding, types.ModelTypeRerank} {
		t.Run(string(kind), func(t *testing.T) {
			model := func(id string, tenant uint64, shared bool) *types.Model {
				return &types.Model{ID: id + "-" + string(kind), Name: id, TenantID: tenant, Type: kind, IsBuiltin: shared, IsDefault: true, Status: types.ModelStatusActive}
			}
			local, first, second := model("local", 1, false), model("old", 1, true), model("new", 2, true)
			require.NoError(t, repo.Create(ctx, local))
			require.NoError(t, repo.Create(ctx, first))
			require.NoError(t, repo.Create(ctx, second))
			for _, tenant := range []uint64{1, 2, 3} {
				catalog, err := repo.List(ctx, tenant, kind, "")
				require.NoError(t, err)
				require.Equal(t, second.ID, types.DefaultModelID(catalog, kind))
			}
			reloaded, err := repo.GetByID(ctx, 1, local.ID)
			require.NoError(t, err)
			require.True(t, reloaded.IsDefault)
			require.Error(t, repo.Create(ctx, first)) // duplicated ID must roll back default replacement
			catalog, err := repo.List(ctx, 3, kind, "")
			require.NoError(t, err)
			require.Equal(t, second.ID, types.PlatformDefaultModelID(catalog, kind))
			require.NoError(t, repo.Update(ctx, first))
			catalog, err = repo.List(ctx, 3, kind, "")
			require.NoError(t, err)
			require.Equal(t, first.ID, types.PlatformDefaultModelID(catalog, kind))
		})
	}
}
