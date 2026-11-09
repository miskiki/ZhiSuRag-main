package plan

import (
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/template"
)

// 列名取自真实材料结构：业务系统导出的表，限定词在列名里，
// 度量词（户数/人数）作后缀。
func sampleTables() []Table {
	return []Table{{
		Table: "k_d1",
		Sheet: "脱贫户和监测对象情况",
		Columns: []Column{
			{Name: "市县", Kind: "text"},
			{Name: "截至目前脱贫户数", Kind: "integer"},
			{Name: "截至目前脱贫人数", Kind: "integer"},
			{Name: "监测对象户数", Kind: "integer"},
			{Name: "监测对象人数", Kind: "integer"},
		},
	}}
}

func TestMatchExact(t *testing.T) {
	m := Matcher{}
	fp := m.plan("a", "s", template.AnchorField{Key: "截至目前脱贫户数", Unit: "户"}, sampleTables())
	if fp.Method != MethodSQL {
		t.Fatalf("完全同名应匹配，实际 %s（%s）", fp.Method, fp.Reason)
	}
	if fp.Column != "截至目前脱贫户数" {
		t.Errorf("列匹配错误: %q", fp.Column)
	}
	if fp.SQL == "" {
		t.Error("应生成 SQL")
	}
}

// 列名包含字段名属于可确定的包含关系。
func TestMatchColumnContainsField(t *testing.T) {
	m := Matcher{}
	fp := m.plan("a", "s", template.AnchorField{Key: "监测对象户数", Unit: "户"}, sampleTables())
	if fp.Method != MethodSQL || fp.Column != "监测对象户数" {
		t.Errorf("应匹配监测对象户数，实际 %s → %q", fp.Method, fp.Column)
	}
}

// 这批反例来自真实误配：按字符重合度评分时它们全部被配错。
// 锁定为回归测试，防止有人再把「相似度」加回来。
func TestMustNotGuessSimilarNames(t *testing.T) {
	m := Matcher{}
	tables := sampleTables()

	bad := []string{
		"由脱贫户纳入户数",     // 完全不同的人群
		"边缘易致贫户数",      // 边缘易致贫 ≠ 脱贫
		"脱贫不稳定户数",      // 另一类监测对象
		"上年末脱贫人口户数",    // 时间点不同
		"脱贫户和监测对象去重户数", // 去重是并集，不是任一群体的户数
		"突发严重困难户数",     // 第三类监测对象
	}
	for _, key := range bad {
		fp := m.plan("a", "s", template.AnchorField{Key: key, Unit: "户"}, tables)
		if fp.Method == MethodSQL {
			t.Errorf("%q 被误配到 %q —— 猜错列产生的错误数字比缺数危险", key, fp.Column)
		}
		if fp.Reason == "" {
			t.Errorf("%q 未匹配时必须给出原因", key)
		}
	}
}

// 派生字段不参与列匹配：它们本来就没有对应的物理列。
func TestDerivedSkipped(t *testing.T) {
	m := Matcher{}
	fp := m.plan("a", "s", template.AnchorField{Key: "四类人员户占比", Unit: "%", Derived: true}, sampleTables())
	if fp.Method != MethodDerived {
		t.Errorf("派生字段应标为 derived，实际 %s", fp.Method)
	}
	if fp.SQL != "" {
		t.Error("派生字段不应生成 SQL")
	}
}

// 文本列不能被聚合。SUM 一个行政区名会得到 0，而 0 看起来像个正常结果。
func TestTextColumnRejected(t *testing.T) {
	m := Matcher{}
	tables := []Table{{
		Table:   "t",
		Sheet:   "脱贫情况",
		Columns: []Column{{Name: "脱贫户数", Kind: "text"}},
	}}
	fp := m.plan("a", "s", template.AnchorField{Key: "脱贫户数", Unit: "户"}, tables)
	if fp.Method != MethodMissing {
		t.Errorf("文本列不应被匹配，实际 %s → %s.%s", fp.Method, fp.Table, fp.Column)
	}
}

// 字段名过于笼统、能匹配上多列时必须放弃。
func TestAmbiguousRejected(t *testing.T) {
	m := Matcher{}
	tables := []Table{{
		Table: "t",
		Sheet: "情况",
		Columns: []Column{
			{Name: "脱贫户数", Kind: "integer"},
			{Name: "监测对象户数", Kind: "integer"},
		},
	}}
	// 「户数」同时被两列包含
	fp := m.plan("a", "s", template.AnchorField{Key: "户数", Unit: "户"}, tables)
	if fp.Method == MethodSQL {
		t.Errorf("歧义字段不应匹配，实际选了 %q", fp.Column)
	}
}

func TestNoMatchGivesReason(t *testing.T) {
	m := Matcher{}
	fp := m.plan("a", "s", template.AnchorField{Key: "雨露计划补助户数", Unit: "户"}, sampleTables())
	if fp.Method != MethodMissing {
		t.Fatal("没有对应列时应为 missing")
	}
	if fp.Reason == "" {
		t.Error("missing 必须有原因，用于生成缺失披露")
	}
}

func TestQuoteIdent(t *testing.T) {
	if got := quoteIdent(`a"b`); got != `"a""b"` {
		t.Errorf("quoteIdent = %s", got)
	}
}

// 用真实模板与真实锚点跑一遍，确保三者能咬合。
func TestBuildWithRealTemplate(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tpls, err := template.Load(filepath.Join(root, "config", "report_templates"))
	if err != nil {
		t.Fatal(err)
	}
	anchors, err := template.LoadAnchors(filepath.Join(root, "config", "report_anchors.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	p := Build(tpls["monitoring"], anchors, sampleTables())

	sqlN := len(p.ByMethod(MethodSQL))
	derivedN := len(p.ByMethod(MethodDerived))
	missingN := len(p.ByMethod(MethodMissing))

	if derivedN == 0 {
		t.Error("monitoring 模板有大量占比指标，应有派生字段")
	}
	if missingN == 0 {
		t.Error("样例表只有 5 列，必然有大量字段取不到")
	}
	t.Logf("monitoring：可 SQL 取数 %d，派生 %d，缺失 %d，合计 %d",
		sqlN, derivedN, missingN, len(p.Fields))

	for _, f := range p.Fields {
		switch f.Method {
		case MethodSQL:
			if f.SQL == "" || f.Table == "" {
				t.Errorf("字段 %s 标为 sql 但缺少 SQL 或表名", f.Key)
			}
		case MethodDerived:
		case MethodMissing:
			if f.Reason == "" {
				t.Errorf("字段 %s 标为 missing 但没有原因", f.Key)
			}
		default:
			t.Errorf("字段 %s 的 method 非法: %q", f.Key, f.Method)
		}
	}
}

func TestMissingReasonsGrouped(t *testing.T) {
	p := Plan{Fields: []FieldPlan{
		{Key: "甲", Method: MethodMissing, Reason: "无对应列"},
		{Key: "乙", Method: MethodMissing, Reason: "无对应列"},
		{Key: "丙", Method: MethodSQL},
	}}
	got := p.MissingReasons()
	if len(got["无对应列"]) != 2 {
		t.Errorf("应按原因分组，实际 %v", got)
	}
}

// 分类组的计算式模板要展开成具体字段：{户数} → {因病户数}，{base} → 锚点声明的分母。
func TestExpandCategoryExpr(t *testing.T) {
	r := template.ResolvedAnchor{
		Base: "{overview_bundle.监测对象总户数}",
		PerCategory: []template.AnchorField{
			{Key: "户数", Unit: "户"},
			{Key: "户占比", Unit: "%", Derived: true},
		},
	}
	got := expandCategoryExpr("{户数} / {base} * 100", "因病", r)
	want := "{因病户数} / {overview_bundle.监测对象总户数} * 100"
	if got != want {
		t.Errorf("得到 %q，期望 %q", got, want)
	}

	// 没有 base 时保持原样，不产生半成品表达式
	if g := expandCategoryExpr("", "因病", r); g != "" {
		t.Errorf("空模板应返回空，实际 %q", g)
	}
}

// 真实锚点表里，6 个分类组锚点都必须声明分母，否则 76 个占比字段算不出来。
func TestCategoryAnchorsHaveBase(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	set, err := template.LoadAnchors(filepath.Join(root, "config", "report_anchors.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"risks_total", "risks_uneliminated", "risks_newly_identified",
		"measures_total_all", "unelim_assistance", "new_assistance",
	} {
		r, ok := set.Resolve(name)
		if !ok {
			t.Fatalf("%s 未定义", name)
		}
		if len(r.Categories) == 0 {
			t.Fatalf("%s 应为分类组", name)
		}
		if r.Base == "" {
			t.Errorf("%s 缺少 base，其分类组占比无法计算", name)
		}
	}
}
