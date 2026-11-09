package plan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/report/llm"
	"github.com/Tencent/WeKnora/internal/report/template"
)

// richTables 模拟一份接近真实的周监测材料：三张表、二十余列，
// 列名采用业务系统导出的常见写法（带时间状语、带人群限定词）。
func richTables() []Table {
	return []Table{
		{
			Table: "k_a", Sheet: "脱贫户和监测对象情况",
			Columns: []Column{
				{Name: "市县", Kind: "text"},
				{Name: "截至目前脱贫户数", Kind: "integer"},
				{Name: "截至目前脱贫人数", Kind: "integer"},
				{Name: "监测对象户数", Kind: "integer"},
				{Name: "监测对象人数", Kind: "integer"},
				{Name: "边缘易致贫户数", Kind: "integer"},
				{Name: "边缘易致贫人数", Kind: "integer"},
				{Name: "脱贫不稳定户数", Kind: "integer"},
				{Name: "脱贫不稳定人数", Kind: "integer"},
				{Name: "突发严重困难户数", Kind: "integer"},
				{Name: "突发严重困难人数", Kind: "integer"},
				{Name: "今年新识别户数", Kind: "integer"},
				{Name: "今年新识别人数", Kind: "integer"},
				{Name: "自然增加人数", Kind: "integer"},
				{Name: "自然减少人数", Kind: "integer"},
			},
		},
		{
			Table: "k_b", Sheet: "风险消除情况",
			Columns: []Column{
				{Name: "市县", Kind: "text"},
				{Name: "已消除风险户数", Kind: "integer"},
				{Name: "已消除风险人数", Kind: "integer"},
				{Name: "未消除风险户数", Kind: "integer"},
				{Name: "未消除风险人数", Kind: "integer"},
				{Name: "帮扶消除户数", Kind: "integer"},
				{Name: "帮扶消除人数", Kind: "integer"},
				{Name: "自然消除户数", Kind: "integer"},
				{Name: "自然消除人数", Kind: "integer"},
			},
		},
		{
			Table: "k_c", Sheet: "帮扶措施落实情况",
			Columns: []Column{
				{Name: "市县", Kind: "text"},
				{Name: "享受帮扶措施户数", Kind: "integer"},
				{Name: "产业帮扶户数", Kind: "integer"},
				{Name: "就业帮扶户数", Kind: "integer"},
				{Name: "就业帮扶人数", Kind: "integer"},
				{Name: "公益岗位帮扶户数", Kind: "integer"},
				{Name: "公益岗位帮扶人数", Kind: "integer"},
			},
		},
	}
}

func TestLiveRefineRichMaterial(t *testing.T) {
	if os.Getenv("REPORT_LLM_LIVE") == "" {
		t.Skip("设置 REPORT_LLM_LIVE=1 才执行真实模型调用")
	}
	root, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	tpls, err := template.Load(filepath.Join(root, "config", "report_templates"))
	if err != nil {
		t.Fatal(err)
	}
	anchors, err := template.LoadAnchors(filepath.Join(root, "config", "report_anchors.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	tables := richTables()
	before := Build(tpls["monitoring"], anchors, tables)
	t.Logf("规则匹配：%d 个字段可取数（共 %d）", len(before.ByMethod(MethodSQL)), len(before.Fields))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	start := time.Now()
	after, err := Refine(ctx, before, tables, llm.New())
	if err != nil {
		t.Fatal(err)
	}

	sqlFields := after.ByMethod(MethodSQL)
	t.Logf("语义匹配后：%d 个字段可取数，耗时 %s", len(sqlFields), time.Since(start).Round(time.Second))
	for _, f := range sqlFields {
		t.Logf("  %-26s → %s", f.Key, f.Column)
	}
}
