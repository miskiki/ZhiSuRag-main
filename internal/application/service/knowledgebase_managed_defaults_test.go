package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type managedDefaultModels struct{ interfaces.ModelService }

func (managedDefaultModels) ListModels(context.Context) ([]*types.Model, error) {
	return []*types.Model{
		{ID: "disabled", Type: types.ModelTypeKnowledgeQA, IsDefault: true},
		{ID: "builtin-chat", Type: types.ModelTypeKnowledgeQA, IsDefault: true, IsBuiltin: true, Status: types.ModelStatusActive},
		{ID: "chat", Type: types.ModelTypeKnowledgeQA, IsDefault: true, Status: types.ModelStatusActive},
		{ID: "embedding", Type: types.ModelTypeEmbedding, Status: types.ModelStatusActive},
	}, nil
}

func TestManagedCreationIgnoresClientProcessingSettings(t *testing.T) {
	t.Setenv("ZHISHU_KB_DEFAULT_TEMPLATES", "")
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(1))
	service := &knowledgeBaseService{modelService: managedDefaultModels{}}
	store := "client-store"
	graph := &types.ExtractConfig{Enabled: true, Text: "graph example"}
	kb := &types.KnowledgeBase{
		ID: "client-id", Name: "Example", SummaryModelID: "client-model",
		VectorStoreID: &store, StorageBackendID: &store,
		ChunkingConfig: types.ChunkingConfig{ChunkSize: 1000},
		ExtractConfig:  graph,
	}

	require.NoError(t, service.ApplyManagedCreationDefaults(ctx, kb))
	require.Empty(t, kb.ID)
	require.Equal(t, "Example", kb.Name)
	require.Equal(t, "chat", kb.SummaryModelID)
	require.Equal(t, "embedding", kb.EmbeddingModelID)
	require.Nil(t, kb.VectorStoreID)
	require.Nil(t, kb.StorageBackendID)
	require.Zero(t, kb.ChunkingConfig.ChunkSize)
	require.Equal(t, graph, kb.ExtractConfig)
	require.True(t, kb.IndexingStrategy.GraphEnabled)
}

func TestManagedCreationInheritsTenantTemplate(t *testing.T) {
	t.Setenv("ZHISHU_KB_DEFAULT_TEMPLATES", `{"1":"template","2":"template"}`)
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(1))
	repo := newFakeKBRepo()
	repo.rows["template"] = &types.KnowledgeBase{
		ID: "template", TenantID: 1, Type: types.KnowledgeBaseTypeDocument,
		SummaryModelID: "admin-chat", EmbeddingModelID: "admin-embedding",
		IndexingStrategy:         types.IndexingStrategy{WikiEnabled: true},
		ChunkingConfig:           types.ChunkingConfig{ChunkSize: 1200},
		QuestionGenerationConfig: &types.QuestionGenerationConfig{Enabled: true},
	}
	service := &knowledgeBaseService{repo: repo, modelService: managedDefaultModels{}}
	kb := &types.KnowledgeBase{Name: "Example"}

	require.NoError(t, service.ApplyManagedCreationDefaults(ctx, kb))
	require.True(t, kb.IsWikiEnabled())
	require.Equal(t, "admin-chat", kb.SummaryModelID)
	require.Equal(t, 1200, kb.ChunkingConfig.ChunkSize)
	require.True(t, kb.QuestionGenerationConfig.Enabled)

	foreign := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(2))
	require.Error(t, service.ApplyManagedCreationDefaults(foreign, &types.KnowledgeBase{Name: "Example"}))
}

func TestGraphOnlyUpdatePreservesProcessingSettings(t *testing.T) {
	repo := newFakeKBRepo()
	template := &types.KnowledgeBase{
		ID: "kb", TenantID: 1, Type: types.KnowledgeBaseTypeDocument,
		SummaryModelID:   "admin-chat",
		IndexingStrategy: types.IndexingStrategy{WikiEnabled: true},
		WikiConfig:       &types.WikiConfig{SynthesisModelID: "wiki-chat"},
		ChunkingConfig:   types.ChunkingConfig{ChunkSize: 1200},
	}
	repo.rows[template.ID] = template
	service := &knowledgeBaseService{repo: repo}

	updated, err := service.UpdateKnowledgeBase(context.Background(), template.ID, "Renamed", "", &types.KnowledgeBaseConfig{
		GraphOnly: &types.ExtractConfig{Enabled: true},
	})
	require.NoError(t, err)
	require.True(t, updated.IndexingStrategy.GraphEnabled)
	require.True(t, updated.IsWikiEnabled())
	require.Equal(t, "wiki-chat", updated.WikiConfig.SynthesisModelID)
	require.Equal(t, 1200, updated.ChunkingConfig.ChunkSize)
	require.Equal(t, "admin-chat", updated.SummaryModelID)
}
