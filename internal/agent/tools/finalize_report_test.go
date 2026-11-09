package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFinalizeReportRequiresLoadedTemplate(t *testing.T) {
	tool := NewFinalizeReportTool(nil)
	args := json.RawMessage(`{"title":"就业分析报告","body_markdown":"# 就业分析报告\n\n正文。","template_id":"employment"}`)
	result, err := tool.Execute(context.Background(), args)
	require.NoError(t, err)
	require.False(t, result.Success)
	require.Nil(t, tool.Result())
	tool.AllowTemplate("employment")
	result, err = tool.Execute(context.Background(), args)
	require.NoError(t, err)
	require.True(t, result.Success, result.Error)
	require.Equal(t, "employment", tool.Result().Snapshot.TemplateID)
}

func TestFinalizeReportRegistryDoesNotTruncateBody(t *testing.T) {
	tool := NewFinalizeReportTool(nil)
	registry := NewToolRegistry()
	registry.SetMaxToolOutputSize(256)
	registry.RegisterTool(tool)
	body := "# 分析报告\n\n" + strings.Repeat("完整数据分析。", 5000)
	args, _ := json.Marshal(map[string]string{"title": "分析报告", "body_markdown": body})
	result, err := registry.ExecuteTool(context.Background(), ToolFinalizeReport, args)
	require.NoError(t, err)
	require.True(t, result.Success, result.Error)
	require.Equal(t, body, tool.Result().Snapshot.BodyMarkdown)
	require.Less(t, len(result.Output), 256)
}

func TestReadReportTemplatePermissionAndCanonicalAsset(t *testing.T) {
	tool := NewReadReportTemplateTool(func(id string) bool { return id == "monitoring" })
	result, err := tool.Execute(context.Background(), json.RawMessage(`{"template_id":"employment"}`))
	require.NoError(t, err)
	require.False(t, result.Success)
	result, err = tool.Execute(context.Background(), json.RawMessage(`{"template_id":"monitoring"}`))
	require.NoError(t, err)
	require.True(t, result.Success)
	require.Contains(t, result.Output, "name: 周监测分析报告")
}

func TestFinalizeReportAppliesTableRuleOnlyToTemplateSkills(t *testing.T) {
	for _, id := range []string{"monitoring", "employment", "bottom_line", ""} {
		for _, body := range []string{"| 指标 | 户数 |\n| --- | --- |\n| 已保障 | 72 |", "<table><tr><td>72</td></tr></table>"} {
			tool := NewFinalizeReportTool(nil)
			if id != "" {
				tool.RequireTemplate(id)
			}
			args, err := json.Marshal(map[string]string{"title": "分析报告", "body_markdown": body})
			require.NoError(t, err)
			result, err := tool.Execute(context.Background(), args)
			require.NoError(t, err)
			require.Equal(t, id == "", result.Success)
			if id != "" {
				require.Contains(t, result.Error, "改写为正文")
			}
		}
	}
}
