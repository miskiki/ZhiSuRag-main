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
	require.NotContains(t, string(tool.Parameters()), "template_id")
	result, err := tool.Execute(context.Background(), args)
	require.NoError(t, err)
	require.False(t, result.Success)
	require.Nil(t, tool.Result())
	tool.AllowTemplate("employment")
	require.Contains(t, string(tool.Parameters()), `"enum":["employment"]`)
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

func TestFinalizeTemplateReportNumbersItsSnapshot(t *testing.T) {
	tool := NewFinalizeReportTool(nil)
	tool.RequireTemplate("employment")
	require.NotContains(t, string(tool.Parameters()), "template_id")
	body := "# 就业分析报告\n\n"
	for _, section := range []string{
		"脱贫劳动力外出就业情况", "就业形式情况", "公益性岗位情况", "帮扶车间情况",
		"雨露计划+实施情况", "系统数据质量情况", "工作要求与对策建议",
	} {
		body += "## " + section + "\n\n### 资料情况\n\n本期以已核验材料为准。\n\n"
	}
	args, err := json.Marshal(map[string]string{"title": "就业分析报告", "body_markdown": body})
	require.NoError(t, err)
	result, err := tool.Execute(context.Background(), args)
	require.NoError(t, err)
	require.True(t, result.Success, result.Error)
	snapshot := tool.Result().Snapshot
	require.Contains(t, snapshot.BodyMarkdown, "## 一、脱贫劳动力外出就业情况\n\n### （一）资料情况")
	require.Contains(t, snapshot.BodyMarkdown, "## 七、工作要求与对策建议")
	require.Equal(t, snapshot.BodyMarkdown, tool.Result().Answer())
}
