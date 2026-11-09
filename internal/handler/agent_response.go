package handler

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
)

// agentUsage contains only the capabilities and choices needed to run a chat.
// Model bindings, prompts, provider IDs, limits and other authoring settings
// stay in the administrator-only configuration.
type agentUsage struct {
	AgentMode          string   `json:"agent_mode"`
	KBSelectionMode    string   `json:"kb_selection_mode"`
	KnowledgeBases     []string `json:"knowledge_bases,omitempty"`
	MCPSelectionMode   string   `json:"mcp_selection_mode"`
	MCPServices        []string `json:"mcp_services,omitempty"`
	SkillsMode         string   `json:"skills_selection_mode"`
	Skills             []string `json:"selected_skills,omitempty"`
	SupportedFileTypes []string `json:"supported_file_types,omitempty"`
	AllowedTools       []string `json:"allowed_tools,omitempty"`
	WebSearch          bool     `json:"web_search_enabled"`
	ImageUpload        bool     `json:"image_upload_enabled"`
}

type agentResponse struct {
	*types.CustomAgent
	Config *types.CustomAgentConfig `json:"config,omitempty"`
	Usage  *agentUsage              `json:"usage,omitempty"`
}

func agentForResponse(ctx context.Context, agent *types.CustomAgent) *agentResponse {
	if agent == nil {
		return nil
	}
	cfg := &agent.Config
	if types.IsSystemAdminFromContext(ctx) {
		return &agentResponse{CustomAgent: agent, Config: cfg}
	}
	return &agentResponse{CustomAgent: agent, Usage: &agentUsage{
		AgentMode: cfg.AgentMode, KBSelectionMode: cfg.KBSelectionMode, KnowledgeBases: cfg.KnowledgeBases,
		MCPSelectionMode: cfg.MCPSelectionMode, MCPServices: cfg.MCPServices,
		SkillsMode: cfg.SkillsSelectionMode, Skills: cfg.SelectedSkills,
		SupportedFileTypes: cfg.SupportedFileTypes, AllowedTools: cfg.AllowedTools,
		WebSearch: cfg.WebSearchEnabled, ImageUpload: cfg.ImageUploadEnabled,
	}}
}

type sharedAgentResponse struct {
	*types.SharedAgentInfo
	Agent *agentResponse `json:"agent"`
}

type organizationAgentResponse struct {
	*types.OrganizationSharedAgentItem
	Agent *agentResponse `json:"agent"`
}
