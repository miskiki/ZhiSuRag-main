package skills

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReportSkillsAvailableWithoutSandbox(t *testing.T) {
	m := NewManager(&ManagerConfig{Enabled: true, ReportSkills: true}, nil)
	require.NoError(t, m.Initialize(context.Background()))
	for _, name := range []string{"report-monitoring", "report-employment", "report-bottom-line"} {
		s, err := m.LoadSkill(context.Background(), name)
		require.NoError(t, err)
		require.Contains(t, s.Instructions, "finalize_report")
		tpl, err := m.ReadSkillFile(context.Background(), name, "template.yaml")
		require.NoError(t, err)
		require.Contains(t, tpl, "sections:")
	}
}

func TestReportSkillsRespectPermissions(t *testing.T) {
	m := NewManager(&ManagerConfig{Enabled: true, ReportSkills: true, AllowedSkills: []string{"report-employment"}}, nil)
	require.NoError(t, m.Initialize(context.Background()))
	require.Len(t, m.GetAllMetadata(), 1)
	_, err := m.LoadSkill(context.Background(), "report-monitoring")
	require.Error(t, err)
	disabled := NewManager(&ManagerConfig{Enabled: false}, nil)
	require.NoError(t, disabled.Initialize(context.Background()))
	require.Empty(t, disabled.GetAllMetadata())
	_, err = disabled.LoadSkill(context.Background(), "report-employment")
	require.Error(t, err)
}
