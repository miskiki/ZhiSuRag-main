package service

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
)

// ApplyManagedCreationDefaults copies processing settings from the workspace's
// administrator-selected template. Without a template, creation uses the
// workspace's default models/storage and the system's default index strategy.
func (s *knowledgeBaseService) ApplyManagedCreationDefaults(ctx context.Context, kb *types.KnowledgeBase) error {
	kind := kb.Type
	if kind == "" {
		kind = types.KnowledgeBaseTypeDocument
	}
	if kind != types.KnowledgeBaseTypeDocument && kind != types.KnowledgeBaseTypeFAQ {
		return apperrors.NewBadRequestError("不支持的知识库类型")
	}
	managed := types.KnowledgeBase{Name: strings.TrimSpace(kb.Name), Description: kb.Description, Type: kind}
	if managed.Name == "" {
		return apperrors.NewBadRequestError("请填写知识库名称")
	}
	managed.IndexingStrategy = types.DefaultIndexingStrategy()
	tenantID := types.MustTenantIDFromContext(ctx)
	var templates map[string]string
	if raw := strings.TrimSpace(os.Getenv("ZHISHU_KB_DEFAULT_TEMPLATES")); raw != "" {
		if err := json.Unmarshal([]byte(raw), &templates); err != nil {
			return apperrors.NewInternalServerError("知识库默认模板配置无效，请联系管理员")
		}
	}
	if id := strings.TrimSpace(templates[strconv.FormatUint(tenantID, 10)]); id != "" {
		template, err := s.repo.GetKnowledgeBaseByID(ctx, id)
		if err != nil || template == nil || template.TenantID != tenantID || template.IsTemporary {
			return apperrors.NewBadRequestError("知识库默认模板不可用，请联系管理员")
		}
		template.EnsureDefaults()
		managed.EmbeddingModelID = template.EmbeddingModelID
		managed.SummaryModelID = template.SummaryModelID
		managed.VectorStoreID = template.VectorStoreID
		managed.StorageBackendID = template.StorageBackendID
		managed.StorageProviderConfig = template.StorageProviderConfig
		if kind == template.Type {
			managed.IndexingStrategy = template.IndexingStrategy
			managed.FAQConfig = template.FAQConfig
			managed.WikiConfig = template.WikiConfig
			managed.ChunkingConfig = template.ChunkingConfig
			managed.ImageProcessingConfig = template.ImageProcessingConfig
			managed.VLMConfig = template.VLMConfig
			managed.ASRConfig = template.ASRConfig
			managed.QuestionGenerationConfig = template.QuestionGenerationConfig
			managed.AutoTagConfig = template.AutoTagConfig
			managed.ExtractConfig = template.ExtractConfig
		}
	}
	if kind == types.KnowledgeBaseTypeDocument && kb.ExtractConfig != nil {
		managed.ExtractConfig = kb.ExtractConfig
		managed.IndexingStrategy.GraphEnabled = kb.ExtractConfig.Enabled
	}
	if !managed.IndexingStrategy.HasAnyIndexing() {
		return apperrors.NewBadRequestError("至少保留一种知识库索引方式")
	}
	if managed.SummaryModelID == "" || managed.EmbeddingModelID == "" {
		models, err := s.modelService.ListModels(ctx)
		if err != nil {
			return err
		}
		if managed.EmbeddingModelID == "" {
			managed.EmbeddingModelID = managedDefaultModelID(models, types.ModelTypeEmbedding)
		}
		if managed.SummaryModelID == "" {
			managed.SummaryModelID = managedDefaultModelID(models, types.ModelTypeKnowledgeQA)
		}
	}
	needsEmbedding := kind == types.KnowledgeBaseTypeFAQ || managed.IndexingStrategy.NeedsEmbedding()
	if managed.SummaryModelID == "" || (needsEmbedding && managed.EmbeddingModelID == "") {
		return apperrors.NewBadRequestError("知识库默认模型未配置，请联系管理员")
	}
	*kb = managed
	return nil
}

func managedDefaultModelID(models []*types.Model, modelType types.ModelType) string {
	var builtinDefault, workspaceFallback, builtinFallback string
	for _, model := range models {
		if model == nil || model.Type != modelType || model.Status != types.ModelStatusActive || model.ID == "" {
			continue
		}
		if model.IsBuiltin {
			if model.IsDefault && builtinDefault == "" {
				builtinDefault = model.ID
			}
			if builtinFallback == "" {
				builtinFallback = model.ID
			}
		} else {
			if model.IsDefault {
				return model.ID
			}
			if workspaceFallback == "" {
				workspaceFallback = model.ID
			}
		}
	}
	if builtinDefault != "" {
		return builtinDefault
	}
	if workspaceFallback != "" {
		return workspaceFallback
	}
	return builtinFallback
}
