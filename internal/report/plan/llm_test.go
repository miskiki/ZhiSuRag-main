package plan

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

type fakeLLM struct {
	responses []string
	calls     int
	prompts   []string
}

func (f *fakeLLM) Complete(_ context.Context, _, user string) (string, error) {
	f.prompts = append(f.prompts, user)
	if f.calls >= len(f.responses) {
		return "", fmt.Errorf("fakeLLM: 没有更多预设响应")
	}
	r := f.responses[f.calls]
	f.calls++
	return r, nil
}

func llmTables() []Table {
	return []Table{{
		Table: "k_d1",
		Sheet: "脱贫户和监测对象情况",
		Columns: []Column{
			{Name: "市县", Kind: "text"},
			{Name: "截至目前脱贫户数", Kind: "integer"},
			{Name: "截至目前脱贫人数", Kind: "integer"},
			{Name: "边缘易致贫户数", Kind: "integer"},
		},
	}}
}

func missingPlan(keys ...string) Plan {
	p := Plan{Template: "t"}
	for _, k := range keys {
		p.Fields = append(p.Fields, FieldPlan{
			Anchor: "a", Key: k, Method: MethodMissing, Reason: reasonNoColumn,
		})
	}
	return p
}

func TestRefineAppliesValidMapping(t *testing.T) {
	f := &fakeLLM{responses: []string{
		`{"mappings":[{"id":1,"table":"k_d1","column":"截至目前脱贫户数"}]}`,
	}}
	p := missingPlan("脱贫人口户数", "其他指标")

	out, err := Refine(context.Background(), p, llmTables(), f)
	if err != nil {
		t.Fatal(err)
	}
	if out.Fields[0].Method != MethodSQL {
		t.Fatalf("应被补全为 sql，实际 %s", out.Fields[0].Method)
	}
	if out.Fields[0].Column != "截至目前脱贫户数" {
		t.Errorf("列名错误: %q", out.Fields[0].Column)
	}
	if !strings.Contains(out.Fields[0].SQL, `"截至目前脱贫户数"`) {
		t.Errorf("SQL 未引用该列: %s", out.Fields[0].SQL)
	}
	if out.Fields[1].Method != MethodMissing {
		t.Error("未映射的字段应保持 missing")
	}
}

// 模型编造列名是常见现象，必须丢弃而不是拼进 SQL。
func TestRefineRejectsInventedColumn(t *testing.T) {
	f := &fakeLLM{responses: []string{
		`{"mappings":[{"id":1,"table":"k_d1","column":"这个列根本不存在"}]}`,
	}}
	out, _ := Refine(context.Background(), missingPlan("某指标"), llmTables(), f)
	if out.Fields[0].Method == MethodSQL {
		t.Error("编造的列名必须被拒绝")
	}
}

func TestRefineRejectsInventedTable(t *testing.T) {
	f := &fakeLLM{responses: []string{
		`{"mappings":[{"id":1,"table":"不存在的表","column":"截至目前脱贫户数"}]}`,
	}}
	out, _ := Refine(context.Background(), missingPlan("某指标"), llmTables(), f)
	if out.Fields[0].Method == MethodSQL {
		t.Error("编造的表名必须被拒绝")
	}
}

// 模型即使被要求直接输出 JSON，也常加代码块标记。
func TestRefineParsesFencedJSON(t *testing.T) {
	f := &llmFenceMock{}
	out, err := Refine(context.Background(), missingPlan("脱贫人口户数"), llmTables(), f)
	if err != nil {
		t.Fatal(err)
	}
	if out.Fields[0].Method != MethodSQL {
		t.Error("代码块包裹的 JSON 也应能解析")
	}
}

type llmFenceMock struct{}

func (llmFenceMock) Complete(context.Context, string, string) (string, error) {
	return "好的，结果如下：\n```json\n{\"mappings\":[{\"id\":1,\"table\":\"k_d1\",\"column\":\"截至目前脱贫户数\"}]}\n```\n以上。", nil
}

func TestRefineErrorsOnGarbage(t *testing.T) {
	f := &fakeLLM{responses: []string{"我无法完成这个任务"}}
	if _, err := Refine(context.Background(), missingPlan("某指标"), llmTables(), f); err == nil {
		t.Fatal("无法解析的输出应报错，不能静默忽略")
	}
}

// 只处理「规则没找到列」的字段；材料确实缺的字段送去做语义匹配是浪费。
func TestRefineSkipsOtherMissingReasons(t *testing.T) {
	f := &fakeLLM{}
	p := Plan{Fields: []FieldPlan{
		{Anchor: "a", Key: "缺材料", Method: MethodMissing, Reason: "该材料未提供"},
	}}
	_, err := Refine(context.Background(), p, llmTables(), f)
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 0 {
		t.Errorf("不该调用模型，实际调用 %d 次", f.calls)
	}
}

func TestRefineBatches(t *testing.T) {
	keys := make([]string, refineBatchSize+5)
	for i := range keys {
		keys[i] = fmt.Sprintf("指标%d", i+1)
	}
	f := &fakeLLM{responses: []string{`{"mappings":[]}`, `{"mappings":[]}`}}

	if _, err := Refine(context.Background(), missingPlan(keys...), llmTables(), f); err != nil {
		t.Fatal(err)
	}
	if len(f.prompts) != 2 {
		t.Errorf("应分 2 批，实际 %d 批", len(f.prompts))
	}
	if !strings.Contains(f.prompts[0], "指标1") || strings.Contains(f.prompts[0], fmt.Sprintf("指标%d", refineBatchSize+1)) {
		t.Error("第一批应含前 40 个字段且不含第 41 个")
	}
}

func TestRefineNilCompleterIsNoop(t *testing.T) {
	p := missingPlan("某指标")
	out, err := Refine(context.Background(), p, llmTables(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Fields[0].Method != MethodMissing {
		t.Error("未提供模型时应原样返回")
	}
}

func TestParseMappingsRejectsOutOfRangeID(t *testing.T) {
	f := &fakeLLM{responses: []string{
		`{"mappings":[{"id":99,"table":"k_d1","column":"截至目前脱贫户数"}]}`,
	}}
	out, err := Refine(context.Background(), missingPlan("某指标"), llmTables(), f)
	if err != nil {
		t.Fatal(err)
	}
	if out.Fields[0].Method == MethodSQL {
		t.Error("越界的 id 应被忽略")
	}
}

// 文本列不能被映射：SUM 一个行政区名会得到 0，看起来像个正常结果。
func TestRefineRejectsTextColumn(t *testing.T) {
	f := &fakeLLM{responses: []string{
		`{"mappings":[{"id":1,"table":"k_d1","column":"市县"}]}`,
	}}
	out, _ := Refine(context.Background(), missingPlan("某指标"), llmTables(), f)
	if out.Fields[0].Method == MethodSQL {
		t.Error("文本列不应被映射为取数目标")
	}
}

// 限定词必须在列名里有落点。模型对这类细粒度区分遵循度有限，
// 实测两轮提示词优化后仍会把「含兜底保障已消除风险户数」配到
// 「已消除风险户数」，必须由代码兜底。
func TestQualifierMustMatch(t *testing.T) {
	cases := []struct{ field, column string }{
		{"含兜底保障已消除风险户数", "已消除风险户数"},
		{"今年消除风险户数", "已消除风险户数"},
		{"上年末脱贫户数", "截至目前脱贫户数"},
		{"脱贫户和监测对象去重户数", "监测对象户数"},
	}
	for _, c := range cases {
		if !violatesQualifier(c.field, c.column) {
			t.Errorf("%q → %q 应被判定为限定词落空", c.field, c.column)
		}
	}

	// 限定词一致时必须放行
	ok := []struct{ field, column string }{
		{"今年新识别户数", "今年新识别户数"},
		{"边缘易致贫户数", "边缘易致贫户数"},
		{"监测对象总户数", "监测对象户数"}, // 无限定词
	}
	for _, c := range ok {
		if violatesQualifier(c.field, c.column) {
			t.Errorf("%q → %q 不应被拒绝", c.field, c.column)
		}
	}
}

func TestRefineRejectsQualifierMismatch(t *testing.T) {
	f := &fakeLLM{responses: []string{
		`{"results":[{"id":1,"table":"k_d1","column":"截至目前脱贫户数"}]}`,
	}}
	out, err := Refine(context.Background(), missingPlan("上年末脱贫户数"), llmTables(), f)
	if err != nil {
		t.Fatal(err)
	}
	if out.Fields[0].Method == MethodSQL {
		t.Error("限定词落空的映射必须被拒绝")
	}
	if out.Fields[0].Reason == "" {
		t.Error("拒绝时必须说明原因")
	}
}

// 真实材料里有「2025年底脱贫人口户数」，它是变化前的基数。
// 「脱贫人口户数」必须取当前值，不能被这条抢走。
func TestQualifierYearEnd(t *testing.T) {
	if !violatesQualifier("脱贫人口户数", "2025年底脱贫人口户数") {
		t.Error("字段无「年底」限定、列名有，应拒绝")
	}
	if violatesQualifier("2025年底脱贫人口户数", "2025年底脱贫人口户数") {
		t.Error("两者都有「年底」限定，不应拒绝")
	}
}
