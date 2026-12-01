package service

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

const knowledgeBaseDefaultTemplateSettingKey = "knowledgebase.default_template"

// ApplyManagedCreationDefaults applies the platform template to new KBs. When
// no platform template has been saved, legacy workspace templates remain the
// compatibility fallback; workspace-owned resource defaults stay local.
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
	platformRaw := ""
	if s.systemSettings != nil {
		platformRaw = strings.TrimSpace(s.systemSettings.GetString(ctx, knowledgeBaseDefaultTemplateSettingKey, "", ""))
	}
	var platformDefaults *types.KnowledgeBaseDefaultTemplate
	if platformRaw != "" {
		var err error
		platformDefaults, err = types.ParseKnowledgeBaseDefaultTemplate(platformRaw)
		if err != nil {
			return apperrors.NewInternalServerError("平台知识库默认配置无效，请联系系统管理员")
		}
	} else {
		if err := applyLegacyTenantKnowledgeBaseTemplate(ctx, s, tenantID, kind, &managed); err != nil {
			return err
		}
	}
	profile := platformDefaults.Profile(kind)
	if profile != nil {
		if err := validatePlatformDefaultModels(ctx, s.modelService, profile); err != nil {
			return err
		}
		applyKnowledgeBaseDefaultProfile(&managed, profile)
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

func applyLegacyTenantKnowledgeBaseTemplate(ctx context.Context, s *knowledgeBaseService, tenantID uint64, kind string, managed *types.KnowledgeBase) error {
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
	return nil
}

func applyKnowledgeBaseDefaultProfile(kb *types.KnowledgeBase, profile *types.KnowledgeBaseDefaultProfile) {
	if profile.SummaryModelID != "" {
		kb.SummaryModelID = profile.SummaryModelID
	}
	if profile.EmbeddingModelID != "" {
		kb.EmbeddingModelID = profile.EmbeddingModelID
	}
	if profile.ChunkingConfig != nil {
		kb.ChunkingConfig = *profile.ChunkingConfig
	}
	if profile.ImageProcessingConfig != nil {
		kb.ImageProcessingConfig = *profile.ImageProcessingConfig
	}
	if profile.VLMConfig != nil {
		kb.VLMConfig = *profile.VLMConfig
	}
	if profile.ASRConfig != nil {
		kb.ASRConfig = *profile.ASRConfig
	}
	if profile.ExtractConfig != nil {
		extract := *profile.ExtractConfig
		kb.ExtractConfig = &extract
		if extract.Enabled {
			kb.IndexingStrategy.GraphEnabled = true
		}
	}
	if profile.FAQConfig != nil {
		faq := *profile.FAQConfig
		kb.FAQConfig = &faq
	}
	if profile.QuestionGenerationConfig != nil {
		questions := *profile.QuestionGenerationConfig
		kb.QuestionGenerationConfig = &questions
	}
	if profile.AutoTagConfig != nil {
		autoTag := *profile.AutoTagConfig
		kb.AutoTagConfig = &autoTag
	}
	if profile.WikiConfig != nil {
		wiki := *profile.WikiConfig
		kb.WikiConfig = &wiki
	}
	if profile.IndexingStrategy != nil {
		kb.IndexingStrategy = *profile.IndexingStrategy
		if kb.ExtractConfig != nil && kb.ExtractConfig.Enabled {
			kb.IndexingStrategy.GraphEnabled = true
		}
	}
}

func validatePlatformDefaultModels(ctx context.Context, modelService interfaces.ModelService, profile *types.KnowledgeBaseDefaultProfile) error {
	models, err := modelService.ListModels(ctx)
	if err != nil {
		return err
	}
	available := make(map[string]*types.Model, len(models))
	for _, model := range models {
		if model != nil {
			available[model.ID] = model
		}
	}
	for _, ref := range knowledgeBaseDefaultModelReferences(profile) {
		if ref.id == "" {
			continue
		}
		model := available[ref.id]
		if model == nil || !model.IsBuiltin || model.Status != types.ModelStatusActive || model.Type != ref.modelType {
			return apperrors.NewBadRequestError("平台知识库默认模型在当前工作空间不可用，请选择已启用的共享模型")
		}
	}
	return nil
}

type knowledgeBaseDefaultModelReference struct {
	id        string
	modelType types.ModelType
}

func knowledgeBaseDefaultModelReferences(p *types.KnowledgeBaseDefaultProfile) []knowledgeBaseDefaultModelReference {
	refs := []knowledgeBaseDefaultModelReference{
		{p.SummaryModelID, types.ModelTypeKnowledgeQA},
		{p.EmbeddingModelID, types.ModelTypeEmbedding},
	}
	if p.ImageProcessingConfig != nil {
		refs = append(refs, knowledgeBaseDefaultModelReference{p.ImageProcessingConfig.ModelID, types.ModelTypeVLLM})
	}
	if p.VLMConfig != nil {
		refs = append(refs, knowledgeBaseDefaultModelReference{p.VLMConfig.ModelID, types.ModelTypeVLLM})
	}
	if p.ASRConfig != nil {
		refs = append(refs, knowledgeBaseDefaultModelReference{p.ASRConfig.ModelID, types.ModelTypeASR})
	}
	if p.AutoTagConfig != nil {
		refs = append(refs, knowledgeBaseDefaultModelReference{p.AutoTagConfig.ModelID, types.ModelTypeKnowledgeQA})
	}
	if p.WikiConfig != nil {
		refs = append(refs, knowledgeBaseDefaultModelReference{p.WikiConfig.SynthesisModelID, types.ModelTypeKnowledgeQA})
	}
	return refs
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
