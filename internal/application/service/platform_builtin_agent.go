package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

var (
	ErrPlatformBuiltinAgentForbidden = errors.New("only a system administrator can configure platform built-in agents")
	ErrPlatformBuiltinAgentModel     = errors.New("platform built-in agents require active shared models of the correct type")
)

type platformBuiltinDefaults struct {
	configs       map[string]types.CustomAgentConfig
	models        map[string]*types.Model
	defaultChat   string
	defaultRerank string
}

func (s *customAgentService) supportsPlatformBuiltinAgents() bool {
	_, ok := s.repo.(interfaces.PlatformBuiltinAgentRepository)
	return ok && s.modelRepo != nil
}

func (s *customAgentService) loadPlatformBuiltinDefaults(ctx context.Context, id string) (*platformBuiltinDefaults, error) {
	repo := s.repo.(interfaces.PlatformBuiltinAgentRepository)
	rows, err := repo.ListPlatformBuiltinConfigs(ctx, id)
	if err != nil {
		return nil, err
	}
	models, err := s.modelRepo.List(ctx, 0, "", "")
	if err != nil {
		return nil, err
	}
	defaults := &platformBuiltinDefaults{
		configs: make(map[string]types.CustomAgentConfig),
		models:  make(map[string]*types.Model),
	}
	var chats int
	var soleChat string
	for _, model := range models {
		if !model.IsBuiltin || model.Status != types.ModelStatusActive {
			continue
		}
		defaults.models[model.ID] = model
		if model.Type == types.ModelTypeKnowledgeQA {
			chats++
			soleChat = model.ID
		}
	}
	defaults.defaultChat = types.PlatformDefaultModelID(models, types.ModelTypeKnowledgeQA)
	defaults.defaultRerank = types.PlatformDefaultModelID(models, types.ModelTypeRerank)
	if defaults.defaultChat == "" && chats == 1 {
		defaults.defaultChat = soleChat
	}
	for _, row := range rows {
		if _, found := defaults.configs[row.ID]; !found {
			defaults.configs[row.ID] = row.Config
		}
	}
	return defaults, nil
}

// applyPlatformModels filters legacy references and validates new writes
// against the same platform model catalog.
func (d *platformBuiltinDefaults) applyPlatformModels(config *types.CustomAgentConfig, strict bool) error {
	fields := []struct {
		value *string
		kind  types.ModelType
	}{
		{&config.ModelID, types.ModelTypeKnowledgeQA},
		{&config.RerankModelID, types.ModelTypeRerank},
		{&config.VLMModelID, types.ModelTypeVLLM},
		{&config.ASRModelID, types.ModelTypeASR},
		{&config.QueryUnderstandModelID, types.ModelTypeKnowledgeQA},
	}
	if config.QuestionSuggestions != nil {
		suggestions := *config.QuestionSuggestions
		config.QuestionSuggestions = &suggestions
		fields = append(fields, struct {
			value *string
			kind  types.ModelType
		}{&suggestions.FollowUps.ModelID, types.ModelTypeKnowledgeQA})
	}
	for _, field := range fields {
		*field.value = strings.TrimSpace(*field.value)
		if *field.value == "" {
			continue
		}
		model := d.models[*field.value]
		if model == nil || model.Type != field.kind {
			if strict {
				return ErrPlatformBuiltinAgentModel
			}
			*field.value = ""
		}
	}
	if !strict && config.ModelID == "" {
		config.ModelID = d.defaultChat
	}
	return nil
}

// Scope the identifiers of private resources to the workspace which owns them.
// Selection modes and retrieval thresholds remain platform-controlled.
func withBuiltinWorkspaceResources(config, local types.CustomAgentConfig) types.CustomAgentConfig {
	config.KnowledgeBases = local.KnowledgeBases
	config.MCPServices = local.MCPServices
	config.SelectedSkills = local.SelectedSkills
	config.SandboxConfigID = local.SandboxConfigID
	config.WebSearchProviderID = local.WebSearchProviderID
	return config
}

// A platform default may narrow an existing cross-workspace share without
// widening the source workspace's selected resources.
func capSharedBuiltinScope(platform, source string) string {
	if source == "none" || (source == "selected" && platform == "all") {
		return source
	}
	return platform
}

func (d *platformBuiltinDefaults) resolve(ctx context.Context, id string, tenantID uint64, local *types.CustomAgent) *types.CustomAgent {
	agent := types.GetBuiltinAgentWithContext(ctx, id, tenantID)
	if agent == nil {
		return nil
	}
	defaultSkills := agent.Config.SelectedSkills
	if config, ok := d.configs[id]; ok {
		agent.Config = config
	}
	var workspaceConfig types.CustomAgentConfig
	if local != nil {
		workspaceConfig = local.Config
		agent.CreatedAt, agent.UpdatedAt = local.CreatedAt, local.UpdatedAt
	}
	agent.Config = withBuiltinWorkspaceResources(agent.Config, workspaceConfig)
	if workspaceConfig.SelectedSkills == nil {
		agent.Config.SelectedSkills = defaultSkills
	}
	_ = d.applyPlatformModels(&agent.Config, false)
	agent.EnsureDefaults()
	if agent.Config.RerankModelID == "" && agent.ID != types.BuiltinReportAnalystID && agentRequiresRerankModel(agent) {
		agent.Config.RerankModelID = d.defaultRerank
	}
	return agent
}

func (s *customAgentService) getPlatformBuiltinAgent(ctx context.Context, id string, tenantID uint64) (*types.CustomAgent, error) {
	local, err := s.repo.GetAgentByID(ctx, id, tenantID)
	if err != nil && !errors.Is(err, repository.ErrCustomAgentNotFound) {
		return nil, err
	}
	defaults, err := s.loadPlatformBuiltinDefaults(ctx, id)
	if err != nil {
		return nil, err
	}
	return defaults.resolve(ctx, id, tenantID, local), nil
}

func (s *customAgentService) savePlatformBuiltinAgent(ctx context.Context, agent *types.CustomAgent, tenantID uint64) (*types.CustomAgent, error) {
	if tenantID == 0 {
		return nil, ErrInvalidTenantID
	}
	if _, apiKey := types.TenantAPIKeyScopeFromContext(ctx); apiKey || !types.IsSystemAdminFromContext(ctx) {
		return nil, ErrPlatformBuiltinAgentForbidden
	}
	workspace := types.GetBuiltinAgentWithContext(ctx, agent.ID, tenantID)
	if workspace == nil {
		return nil, ErrAgentNotFound
	}
	defaults, err := s.loadPlatformBuiltinDefaults(ctx, agent.ID)
	if err != nil {
		return nil, err
	}
	workspace.Config = agent.Config
	if err := defaults.applyPlatformModels(&workspace.Config, true); err != nil {
		return nil, err
	}
	workspace.EnsureDefaults()
	if err := workspace.Config.QuestionSuggestions.Validate(); err != nil {
		return nil, err
	}
	workspace.UpdatedAt = time.Now()
	platform := *workspace
	platform.TenantID = 0
	platform.Config = withBuiltinWorkspaceResources(workspace.Config, types.CustomAgentConfig{})
	repo := s.repo.(interfaces.PlatformBuiltinAgentRepository)
	if err := repo.SavePlatformBuiltinConfig(ctx, &platform, workspace); err != nil {
		return nil, err
	}
	return workspace, nil
}
