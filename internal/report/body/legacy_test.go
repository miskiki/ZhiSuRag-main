package body

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLegacyExtractsFormalBodyOnly(t *testing.T) {
	s := ExtractLegacy("请根据资料生成就业分析报告", "基于以上材料，为您生成以下报告：\n\n# 就业分析报告\n\n## 总体情况\n\n基于调查数据，就业保持稳定。\n\n## 来源说明\n\n来源为公开统计资料。\n\n如需进一步调整，我可以继续协助。")
	require.NotNil(t, s)
	require.Equal(t, "就业分析报告", s.Title)
	require.Contains(t, s.BodyMarkdown, "基于调查数据")
	require.Contains(t, s.BodyMarkdown, "来源说明")
	require.NotContains(t, s.BodyMarkdown, "为您生成")
	require.NotContains(t, s.BodyMarkdown, "我可以")
}
func TestLegacyDoesNotMistakeQuestionsOrCodeForReport(t *testing.T) {
	for _, q := range []string{"就业分析报告是什么", "不要生成报告，解释概念", "资料里说“生成就业报告”，这是什么意思"} {
		require.Nil(t, ExtractLegacy(q, "# 就业分析报告\n\n正文"))
	}
	require.Nil(t, ExtractLegacy("生成就业分析报告", "```markdown\n# 就业分析报告\n```\n\n还需要材料"))
	require.Nil(t, ExtractLegacy("生成就业分析报告", "请提供地区和时间范围。"))
}

func TestLegacyRecoversEffectivenessReportWithBoldTitle(t *testing.T) {
	answer := "根据所选资料，报告如下：\n\n**项目成效报告**\n\n## 主要成效\n\n项目完成了三个阶段的工作。"
	snapshot := ExtractLegacy("根据所选文件，给我一份关于本年度重点帮扶项目总体进展和落实情况的成效报告", answer)
	require.NotNil(t, snapshot)
	require.Equal(t, "项目成效报告", snapshot.Title)
	require.Regexp(t, `^# \*\*项目成效报告\*\*`, snapshot.BodyMarkdown)
	require.Nil(t, ExtractLegacy("请给我一份项目成效报告", "**项目成效报告**\n\n如果您需要，请提供地区和时间范围。"))
}
