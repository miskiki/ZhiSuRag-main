package body

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtractCompletedTemplateKeepsApprovedPlainTextReportExportable(t *testing.T) {
	answer := `示范区兜底保障分析报告

一、全省兜底保障总述与去重比对
去重后已保障72户。

二、脱贫人口中兜底保障情况
未提供。

三、监测对象中兜底保障情况
未提供。

四、脱贫户和监测对象去重比对
未提供。

五、2026年以来新识别监测对象比对情况
未提供。

六、未消除风险监测对象比对情况
未提供。

七、民政新增低保和监测对象比对情况
未提供。

如需进一步说明，请告诉我。`
	result := ExtractCompletedTemplate("bottom_line", answer)
	require.NotNil(t, result)
	require.Equal(t, "bottom_line", result.TemplateID)
	require.Contains(t, result.BodyMarkdown, "## 五、2026年以来新识别监测对象比对情况")
	require.Contains(t, result.BodyMarkdown, "去重后已保障72户。")
	require.Nil(t, ExtractCompletedTemplate("bottom_line", answer+"\n\n| 指标 | 户数 |\n| --- | --- |\n| 已保障 | 72 |"))
	require.NotContains(t, result.BodyMarkdown, "如需进一步")
	require.Nil(t, ExtractCompletedTemplate("bottom_line", strings.Split(answer, "六、")[0]))
	require.Nil(t, ExtractCompletedTemplate("monitoring", answer))
}

func TestExtractCompletedTemplateCorrectsRepeatedHeadingWord(t *testing.T) {
	answer := `# 周监测分析报告
## 总体情况
## 脱贫人口情况
## 防止返贫致贫对象新识别情况
## 防止返贫致贫对象风险消除情况
## 防止返贫致贫致贫对象主要致（返）贫风险情况
## 防止返贫致贫对象享受帮扶措施情况
## 防止返贫致贫对象收入情况
## 三线预警情况
## 数据监测需要重点关注方面
省级合计以原表为准。`
	result := ExtractCompletedTemplate("monitoring", answer)
	require.NotNil(t, result)
	require.Equal(t, "monitoring", result.TemplateID)
	require.Contains(t, result.BodyMarkdown, "## 五、防止返贫致贫对象主要致（返）贫风险情况")
}

func TestRequiredTemplateSectionNeedsBody(t *testing.T) {
	body := `# 关于就业帮扶等工作监测分析报告
## 脱贫劳动力外出就业情况
### 总体情况
## 就业形式情况
本期材料提供就业帮扶覆盖数据。
`
	_, missing := NormalizeTemplateOutline("employment", body)
	require.Equal(t, "脱贫劳动力外出就业情况", missing)
}

func TestNumberTemplateHeadingsPreservesTitleExistingNumbersAndCode(t *testing.T) {
	body := "# 就业分析报告\n\n## 一、总体\n\n### 人员\n\n#### 指标\n\n### （二）分布\n\n" +
		"```md\n## 代码示例\n```\n\n## 下一章\n\n### **地区**\n\n> ## 引用标题\n"
	got := NumberTemplateHeadings("就业分析报告", body)
	want := "# 就业分析报告\n\n## 一、总体\n\n### （一）人员\n\n#### 1. 指标\n\n### （二）分布\n\n" +
		"```md\n## 代码示例\n```\n\n## 二、下一章\n\n### （一）**地区**\n\n> ## 引用标题\n"
	require.Equal(t, want, got)
	require.Equal(t, got, NumberTemplateHeadings("就业分析报告", got))
}
