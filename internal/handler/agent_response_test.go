package handler

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestAgentResponseSeparatesUsageFromConfiguration(t *testing.T) {
	agent := &types.CustomAgent{ID: "agent", Config: types.CustomAgentConfig{
		AgentMode: types.AgentModeSmartReasoning, SystemPrompt: "private instruction",
		SelectedSkills: []string{"report-employment"},
	}}
	for _, role := range []types.TenantRole{types.TenantRoleOwner, types.TenantRoleAdmin, types.TenantRoleContributor, types.TenantRoleViewer} {
		ctx := context.WithValue(context.Background(), types.TenantRoleContextKey, role)
		body, err := json.Marshal(agentForResponse(ctx, agent))
		require.NoError(t, err)
		require.NotContains(t, string(body), "\"config\"")
		require.NotContains(t, string(body), "private instruction")
		require.Contains(t, string(body), "report-employment")
	}
	ctx := context.WithValue(context.Background(), types.SystemAdminContextKey, true)
	body, err := json.Marshal(agentForResponse(ctx, agent))
	require.NoError(t, err)
	require.Contains(t, string(body), "\"config\"")
	require.Contains(t, string(body), "private instruction")
}
