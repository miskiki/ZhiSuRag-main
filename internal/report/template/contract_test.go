package template

import (
	"strings"
	"testing"
)

func testTemplate() *Template {
	return &Template{
		ID:             "t",
		Name:           "测试",
		ExportTemplate: "periodic",
		Sections: []Section{
			{ID: "s_full", Title: "全有", Level: 1, Guideline: "g"},
			{ID: "s_part", Title: "部分有", Level: 1, Guideline: "g"},
			{ID: "s_none", Title: "全无", Level: 1, Guideline: "g",
				OmissionDisclosure: "自定义披露：材料未提供。"},
			{ID: "s_noind", Title: "无指标", Level: 1, Guideline: "g"},
		},
		Indicators: []Indicator{
			{Key: "a", Label: "指标甲", Section: "s_full", Patterns: []string{"户数"}},
			{Key: "b", Label: "指标乙", Section: "s_full", Patterns: []string{"人数"}},
			{Key: "c", Label: "指标丙", Section: "s_part", Patterns: []string{"消除率"}},
			{Key: "d", Label: "指标丁", Section: "s_part", Patterns: []string{"不存在的东西"}},
			{Key: "e", Label: "指标戊", Section: "s_none", Patterns: []string{"完全没有"}},
		},
	}
}

func testFiles() []MaterialFile {
	return []MaterialFile{{
		Title: "数据材料一.xlsx",
		Tables: []MaterialTable{{
			Name:    "统计表",
			Columns: []string{"市县", "户数", "人数", "消除率"},
		}},
	}}
}

func TestEvaluateMarksPresentAndAbsent(t *testing.T) {
	res := Evaluate(testTemplate(), testFiles())

	if !res.HasTableMaterial {
		t.Fatal("有表格材料却报告没有")
	}
	for key, want := range map[string]bool{"a": true, "b": true, "c": true, "d": false, "e": false} {
		st, ok := res.Indicator(key)
		if !ok {
			t.Fatalf("缺少指标 %s 的状态", key)
		}
		if st.Present != want {
			t.Errorf("指标 %s present = %v, want %v", key, st.Present, want)
		}
	}
	if got, want := res.Total, 5; got != want {
		t.Errorf("指标总数 = %d, want %d", got, want)
	}
	if got, want := res.Absent, 2; got != want {
		t.Errorf("缺失数 = %d, want %d", got, want)
	}
}

func TestEvaluateMatchesOnSheetAndTitle(t *testing.T) {
	// 指标藏在文件名或工作表名里：真实报表常见"新增低保"这类以业务名命名的表。
	tpl := &Template{
		Sections: []Section{{ID: "s1", Title: "A", Level: 1, Guideline: "g"}},
		Indicators: []Indicator{
			{Key: "x", Label: "低保", Section: "s1", Patterns: []string{"新增.*低保"}},
		},
	}
	files := []MaterialFile{{
		Title:  "2026年民政新增低保名单.xlsx",
		Tables: []MaterialTable{{Name: "新增低保", Columns: []string{"姓名"}}},
	}}
	if st, _ := Evaluate(tpl, files).Indicator("x"); !st.Present {
		t.Error("文件名与表名中的指标应命中")
	}
}

func TestEvaluateOmitsFullyAbsentSection(t *testing.T) {
	res := Evaluate(testTemplate(), testFiles())

	d, ok := res.Sections["s_none"]
	if !ok {
		t.Fatal("缺少 s_none 的决策")
	}
	if !d.Omitted {
		t.Error("全部指标缺失的章节应标记跳过")
	}
	if d.Disclosure == "" {
		t.Error("跳过章节必须给出披露文案")
	}
	if !strings.Contains(d.Disclosure, "自定义披露") {
		t.Errorf("应优先使用章节自带的披露文案，实际: %q", d.Disclosure)
	}
}

func TestEvaluateKeepsPartialSectionWithNote(t *testing.T) {
	res := Evaluate(testTemplate(), testFiles())

	d, ok := res.Sections["s_part"]
	if !ok {
		t.Fatal("缺少 s_part 的决策")
	}
	if d.Omitted {
		t.Error("部分指标存在时不应整节跳过")
	}
	if len(d.MissingLabels) != 1 || d.MissingLabels[0] != "指标丁" {
		t.Errorf("缺失指标记录 = %v, want [指标丁]", d.MissingLabels)
	}
}

func TestEvaluateDefaultDisclosureListsMissing(t *testing.T) {
	tpl := &Template{
		Sections: []Section{{ID: "s1", Title: "A", Level: 1, Guideline: "g"}}, // 无自定义披露
		Indicators: []Indicator{
			{Key: "a", Label: "甲", Section: "s1", Patterns: []string{"不存在的甲"}},
		},
	}
	res := Evaluate(tpl, testFiles())
	d := res.Sections["s1"]
	if !d.Omitted {
		t.Fatal("应跳过")
	}
	if !strings.Contains(d.Disclosure, "甲") {
		t.Errorf("默认披露应列出缺失指标名，实际: %q", d.Disclosure)
	}
	if !strings.Contains(d.Disclosure, "不以其他口径替代或估算") {
		t.Errorf("默认披露应包含不估算声明，实际: %q", d.Disclosure)
	}
}

func TestEvaluateLeavesSectionsWithoutIndicators(t *testing.T) {
	res := Evaluate(testTemplate(), testFiles())
	if _, exists := res.Sections["s_noind"]; exists {
		t.Error("没有契约指标的章节不应被契约触碰")
	}
}

func TestEvaluateWithoutTableMaterialFailsOpen(t *testing.T) {
	res := Evaluate(testTemplate(), []MaterialFile{{Title: "说明.docx"}})
	if res.HasTableMaterial {
		t.Fatal("没有表格材料却报告有")
	}
	for id := range res.Sections {
		if res.Sections[id].Omitted {
			t.Errorf("无表格材料时不应跳过章节 %s（无法判断，宁可不判）", id)
		}
	}
}

func TestEvaluateGlobalNoteOnLowCoverage(t *testing.T) {
	res := Evaluate(testTemplate(), testFiles())
	// 缺失 2/5 = 40%，低于 50%，不应触发全局提示
	if len(res.GlobalNotes) != 0 {
		t.Errorf("覆盖率 60%% 不应触发全局提示，实际: %v", res.GlobalNotes)
	}

	tpl := testTemplate()
	tpl.Indicators = append(tpl.Indicators,
		Indicator{Key: "f", Label: "己", Section: "s_full", Patterns: []string{"没有己"}},
		Indicator{Key: "g", Label: "庚", Section: "s_full", Patterns: []string{"没有庚"}})
	res = Evaluate(tpl, testFiles())
	if len(res.GlobalNotes) == 0 {
		t.Fatal("缺失 4/7 ≥ 50% 应触发全局提示")
	}
	note := res.GlobalNotes[0]
	if !strings.Contains(note, "4/7") {
		t.Errorf("全局提示应给出缺失计数，实际: %q", note)
	}
}

// TestEvaluateOnRealTemplate 用真实模板跑一遍，确保契约与模板 YAML
// 互相咬合，而不是各自都过、合起来失效。
//
// 列名刻意用"工作表名 + 通用列名"的真实结构：指标正则是照着这种材料写的，
// 合成出不真实的列名（比如直接叫"脱贫户数"）只会测出假阴性。
func TestEvaluateOnRealTemplate(t *testing.T) {
	templates, err := Load(repoTemplates(t))
	if err != nil {
		t.Fatal(err)
	}
	res := Evaluate(templates["monitoring"], []MaterialFile{{
		Title: "（第31期）数据材料一0826.xlsx",
		Tables: []MaterialTable{
			{Name: "脱贫户和监测对象情况", Columns: []string{"市县", "户数", "人数"}},
			{Name: "帮扶措施落实", Columns: []string{"市县", "帮扶措施", "户数"}},
		},
	}})

	if st, _ := res.Indicator("population_scale"); !st.Present {
		t.Error("「脱贫户…户数」应命中 population_scale")
	}
	if st, _ := res.Indicator("monitor_scale"); !st.Present {
		t.Error("「监测对象…人数」应命中 monitor_scale")
	}
	if st, _ := res.Indicator("assistance_measures"); !st.Present {
		t.Error("「帮扶措施…户数」应命中 assistance_measures")
	}
	if st, _ := res.Indicator("income_distribution"); st.Present {
		t.Error("没有收入分档列，income_distribution 不应命中")
	}

	// 总体情况一节：两个指标都在 → 保留且无缺失
	if d := res.Sections["sec_overview"]; d.Omitted {
		t.Error("sec_overview 不应整节跳过")
	} else if len(d.MissingLabels) != 0 {
		t.Errorf("sec_overview 不应有缺失指标: %v", d.MissingLabels)
	}

	// 收入一节：6 个分档列全无 → 跳过
	if d := res.Sections["sec_income"]; !d.Omitted {
		t.Error("sec_income 指标全缺，应跳过")
	}

	// 8 个指标命中 3 个，缺失 5/8 应触发全局提示
	if len(res.GlobalNotes) == 0 {
		t.Error("覆盖率 3/8 应触发全局提示")
	}
}
