package generate

import (
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/fetch"
	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/template"
)

func fixturePlan() plan.Plan {
	return plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: "overview_bundle", Section: "sec_overview", Key: "脱贫人口户数", Unit: "户", Method: plan.MethodSQL},
		{Anchor: "overview_bundle", Section: "sec_overview", Key: "已消除风险比例", Unit: "%", Method: plan.MethodDerived},
		{Anchor: "overview_bundle", Section: "sec_overview", Key: "收入分布", Unit: "户", Method: plan.MethodMissing},
		{Anchor: "population_bundle", Section: "sec_population", Key: "自然增加人数", Unit: "人", Method: plan.MethodSQL},
	}}
}

func fixtureFetch() fetch.Result {
	r := fetch.Result{Values: map[string]float64{}}
	r.Values["overview_bundle.脱贫人口户数"] = 98765
	r.Values["overview_bundle.已消除风险比例"] = 88.6
	r.Values["population_bundle.自然增加人数"] = 350
	return r
}

func TestComposeIncludesGuidelineAndData(t *testing.T) {
	s := template.Section{
		ID:        "sec_overview",
		Title:     "总体情况",
		Level:     1,
		Guideline: "按公文总体情况表述：全省脱贫人口规模、风险消除率。",
	}
	in := compose(s, fixturePlan(), fixtureFetch())
	p := in.prompt()

	if !strings.Contains(p, "按公文总体情况表述") {
		t.Error("提示词必须包含写作规范原文")
	}
	if !strings.Contains(p, "脱贫人口户数：98765 户") {
		t.Errorf("数据行格式错误，实际提示词:\n%s", p)
	}
	// 百分比保留一位小数
	if !strings.Contains(p, "88.6%") {
		t.Error("百分比应按一位小数呈现")
	}
	if !strings.Contains(p, "收入分布") {
		t.Error("缺失指标必须列出，供模型披露")
	}
	if !strings.Contains(p, "不要标题、不要序号") {
		t.Error("应包含输出格式约束")
	}
}

func TestHasData(t *testing.T) {
	s := template.Section{ID: "sec_overview"}
	if !hasData(s, fixturePlan(), fixtureFetch()) {
		t.Error("有值的章节应判为有数据")
	}

	empty := template.Section{ID: "sec_income"}
	if hasData(empty, fixturePlan(), fixtureFetch()) {
		t.Error("无对应字段的章节应判为无数据")
	}
}

func TestOmissionTextFallsBack(t *testing.T) {
	s := template.Section{ID: "sec_overview"}
	got := omissionText(s, fixturePlan())
	if !strings.Contains(got, "待核验") || strings.Contains(got, "材料未提供") {
		t.Errorf("无自带披露时应生成默认文案，实际: %q", got)
	}

	s.OmissionDisclosure = "经核查材料未下发专项台账。"
	if got := omissionText(s, fixturePlan()); !strings.Contains(got, "待核验") {
		t.Error("有取数计划时仍须明确待核验")
	}
	if got := omissionText(s, plan.Plan{}); got != s.OmissionDisclosure {
		t.Error("无取数计划的可选章节应使用模板披露")
	}
}

func TestCleanBody(t *testing.T) {
	in := "### 总体情况\n\n**本期**数据平稳。\n一、总体情况\n其余内容。"
	got := cleanBody(in, "总体情况")
	if strings.Contains(got, "#") || strings.Contains(got, "**") {
		t.Errorf("Markdown 标记应被清理: %q", got)
	}
	if strings.Contains(got, "一、总体情况") {
		t.Errorf("重复标题应被去掉: %q", got)
	}
	if !strings.Contains(got, "其余内容") {
		t.Errorf("正文不应被误删: %q", got)
	}
}

func TestSplitSpans(t *testing.T) {
	in := "第一句话。第二句话；第三句话！\n第四句话"
	got := splitSpans(in)
	if len(got) != 4 {
		t.Fatalf("应拆成 4 句，实际 %d: %v", len(got), got)
	}
	if got[0].Text != "第一句话。" || got[3].Text != "第四句话" {
		t.Errorf("拆分结果不正确: %v", got)
	}
	// 空文本不产生 span——空 span 会让核验误判
	if len(splitSpans("   ")) != 0 {
		t.Error("空白文本不应产生 span")
	}
}
