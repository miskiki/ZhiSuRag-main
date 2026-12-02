package service

import (
	"context"
	"strings"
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
		{ID: "builtin-embedding", Type: types.ModelTypeEmbedding, IsBuiltin: true, Status: types.ModelStatusActive},
		{ID: "chat", Type: types.ModelTypeKnowledgeQA, IsDefault: true, Status: types.ModelStatusActive},
		{ID: "embedding", Type: types.ModelTypeEmbedding, Status: types.ModelStatusActive},
	}, nil
}

type managedDefaultsSettings struct {
	interfaces.SystemSettingService
	raw string
}

func (s managedDefaultsSettings) GetString(context.Context, string, string, string) string {
	return s.raw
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
	require.Equal(t, "builtin-chat", kb.SummaryModelID)
	require.Equal(t, "embedding", kb.EmbeddingModelID)
	require.Nil(t, kb.VectorStoreID)
	require.Nil(t, kb.StorageBackendID)
	require.Zero(t, kb.ChunkingConfig.ChunkSize)
	require.Nil(t, kb.ExtractConfig)
	require.False(t, kb.IndexingStrategy.GraphEnabled)
}

func TestManagedCreationFollowsCurrentPlatformDefaultsAcrossWorkspaces(t *testing.T) {
	t.Setenv("ZHISHU_KB_DEFAULT_TEMPLATES", "")
	service := &knowledgeBaseService{
		modelService:   managedDefaultModels{},
		systemSettings: managedDefaultsSettings{raw: `{"document":{},"faq":{}}`},
	}
	for _, tenant := range []uint64{1, 42} {
		ctx := context.WithValue(context.Background(), types.TenantIDContextKey, tenant)
		kb := &types.KnowledgeBase{Name: "Example"}
		require.NoError(t, service.ApplyManagedCreationDefaults(ctx, kb))
		require.Equal(t, "builtin-chat", kb.SummaryModelID)
	}
}

func TestManagedCreationUsesPlatformDefaults(t *testing.T) {
	t.Setenv("ZHISHU_KB_DEFAULT_TEMPLATES", `{"1":"workspace-template"}`)
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(1))
	repo := newFakeKBRepo()
	legacyStore := "workspace-store"
	repo.rows["workspace-template"] = &types.KnowledgeBase{
		ID: "workspace-template", TenantID: 1, Type: types.KnowledgeBaseTypeDocument,
		SummaryModelID: "workspace-chat", EmbeddingModelID: "workspace-embedding",
		VectorStoreID: &legacyStore, StorageBackendID: &legacyStore,
	}
	settings := managedDefaultsSettings{raw: `{"document":{"summary_model_id":"builtin-chat","embedding_model_id":"builtin-embedding","chunking_config":{"chunk_size":1200,"chunk_overlap":50},"indexing_strategy":{"vector_enabled":true,"keyword_enabled":true,"wiki_enabled":true}},"faq":{"summary_model_id":"builtin-chat","embedding_model_id":"builtin-embedding","faq_config":{"index_mode":"question_only","question_index_mode":"separate"}}}`}
	service := &knowledgeBaseService{repo: repo, modelService: managedDefaultModels{}, systemSettings: settings}
	store := "workspace-resource"

	document := &types.KnowledgeBase{
		Name: "Document", Type: types.KnowledgeBaseTypeDocument,
		SummaryModelID: "client-model", VectorStoreID: &store, StorageBackendID: &store,
		ChunkingConfig: types.ChunkingConfig{ChunkSize: 77},
		ExtractConfig:  &types.ExtractConfig{Enabled: true, Text: "client graph"},
	}
	require.NoError(t, service.ApplyManagedCreationDefaults(ctx, document))
	require.Equal(t, "Document", document.Name)
	require.Equal(t, "builtin-chat", document.SummaryModelID)
	require.Equal(t, "builtin-embedding", document.EmbeddingModelID)
	require.Equal(t, 1200, document.ChunkingConfig.ChunkSize)
	require.True(t, document.IndexingStrategy.WikiEnabled)
	require.Nil(t, document.ExtractConfig)
	require.Nil(t, document.VectorStoreID)
	require.Nil(t, document.StorageBackendID)

	faq := &types.KnowledgeBase{Name: "FAQ", Type: types.KnowledgeBaseTypeFAQ}
	require.NoError(t, service.ApplyManagedCreationDefaults(ctx, faq))
	require.Equal(t, "builtin-chat", faq.SummaryModelID)
	require.Equal(t, "builtin-embedding", faq.EmbeddingModelID)
	require.Equal(t, types.FAQIndexModeQuestionOnly, faq.FAQConfig.IndexMode)
	require.Equal(t, types.FAQQuestionIndexModeSeparate, faq.FAQConfig.QuestionIndexMode)
}

func TestManagedCreationRejectsUnavailablePlatformModel(t *testing.T) {
	t.Setenv("ZHISHU_KB_DEFAULT_TEMPLATES", "")
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(1))
	for name, modelID := range map[string]string{
		"missing in target workspace":   "workspace-only-model",
		"available but workspace-owned": "chat",
	} {
		t.Run(name, func(t *testing.T) {
			service := &knowledgeBaseService{
				modelService:   managedDefaultModels{},
				systemSettings: managedDefaultsSettings{raw: `{"document":{"summary_model_id":"` + modelID + `"}}`},
			}
			err := service.ApplyManagedCreationDefaults(ctx, &types.KnowledgeBase{Name: "Example"})
			require.Error(t, err)
			require.True(t, strings.Contains(err.Error(), "共享模型"), err.Error())
		})
	}
}

func TestManagedCreationInheritsTenantTemplateButPrefersGlobalDefaultModel(t *testing.T) {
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
	require.Equal(t, "builtin-chat", kb.SummaryModelID)
	require.Equal(t, "admin-embedding", kb.EmbeddingModelID)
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
		ExtractConfig:    &types.ExtractConfig{CustomInstructions: "administrator rules"},
	}
	repo.rows[template.ID] = template
	service := &knowledgeBaseService{repo: repo}

	enabled := true
	updated, err := service.UpdateKnowledgeBase(context.Background(), template.ID, "Renamed", "", &types.KnowledgeBaseConfig{
		GraphEnabled: &enabled,
	})
	require.NoError(t, err)
	require.True(t, updated.IndexingStrategy.GraphEnabled)
	require.True(t, updated.IsWikiEnabled())
	require.Equal(t, "wiki-chat", updated.WikiConfig.SynthesisModelID)
	require.Equal(t, 1200, updated.ChunkingConfig.ChunkSize)
	require.Equal(t, "admin-chat", updated.SummaryModelID)
	require.Equal(t, "administrator rules", updated.ExtractConfig.CustomInstructions)
}

func TestWikiSwitchPreservesManagedSettingsAndRequiresAnIndex(t *testing.T) {
	repo := newFakeKBRepo()
	kb := &types.KnowledgeBase{
		ID: "kb", TenantID: 1, Type: types.KnowledgeBaseTypeDocument,
		SummaryModelID: "admin-chat", IndexingStrategy: types.DefaultIndexingStrategy(),
		WikiConfig: &types.WikiConfig{SynthesisModelID: "wiki-chat"},
	}
	kb.SetGraphEnabled(true)
	repo.rows[kb.ID] = kb
	service := &knowledgeBaseService{repo: repo}
	ctx := context.Background()
	for _, enabled := range []bool{true, false, true} {
		updated, err := service.UpdateKnowledgeBase(ctx, kb.ID, "kb", "", &types.KnowledgeBaseConfig{WikiEnabled: &enabled})
		require.NoError(t, err)
		require.Equal(t, enabled, updated.IsWikiEnabled())
		require.True(t, updated.IsGraphEnabled())
		require.True(t, updated.IsVectorEnabled())
		require.Equal(t, "wiki-chat", updated.WikiConfig.SynthesisModelID)
		require.Equal(t, "admin-chat", updated.SummaryModelID)
	}
	soleIndex := &types.KnowledgeBase{ID: "wiki-only", IndexingStrategy: types.IndexingStrategy{WikiEnabled: true}}
	repo.rows[soleIndex.ID] = soleIndex
	disabled := false
	_, err := service.UpdateKnowledgeBase(ctx, soleIndex.ID, "kb", "", &types.KnowledgeBaseConfig{WikiEnabled: &disabled})
	require.ErrorContains(t, err, "至少保留一种知识库索引方式")
}
