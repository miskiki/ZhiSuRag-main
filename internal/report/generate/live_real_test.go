package generate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/report/fetch"
	"github.com/Tencent/WeKnora/internal/report/llm"
	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/render"
	"github.com/Tencent/WeKnora/internal/report/render/docx"
	"github.com/Tencent/WeKnora/internal/report/render/pdf"
	"github.com/Tencent/WeKnora/internal/report/source/tabular"
	"github.com/Tencent/WeKnora/internal/report/template"
)

// TestLiveRealMaterial 用真实周监测材料跑完整生成。
//
//	REPORT_LLM_LIVE=1 REPORT_LIVE_XLSX=<path> go test ./internal/report/generate/ -run TestLiveRealMaterial -v
func TestLiveRealMaterial(t *testing.T) {
	xlsx := os.Getenv("REPORT_LIVE_XLSX")
	if os.Getenv("REPORT_LLM_LIVE") == "" || xlsx == "" {
		t.Skip("需同时设置 REPORT_LLM_LIVE=1 与 REPORT_LIVE_XLSX")
	}

	ctx := context.Background()
	dir := t.TempDir()
	store, err := tabular.NewStore(filepath.Join(dir, "db"), tabular.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	ref := tabular.Ref{TenantID: 1, KnowledgeID: "real"}
	start := time.Now()
	parsed, err := store.Ensure(ctx, ref, tabular.Source{
		Path: xlsx, FileType: "xlsx", SHA256: "real-sha", DisplayName: "周监测.xlsx",
	})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	t.Logf("解析：%d 张表，耗时 %s", len(parsed.Tables), time.Since(start).Round(time.Second))

	// 转成取数计划用的表结构
	tables := make([]plan.Table, 0, len(parsed.Tables))
	cols := 0
	for _, tb := range parsed.Tables {
		cs := make([]plan.Column, 0, len(tb.Columns))
		for _, c := range tb.Columns {
			cs = append(cs, plan.Column{Name: c.Name, Kind: string(c.Kind)})
			cols++
		}
		tables = append(tables, plan.Table{Table: tb.Table, Sheet: tb.Sheet, Columns: cs})
	}
	t.Logf("共 %d 列", cols)

	root, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	tpls, err := template.Load(filepath.Join(root, "config", "report_templates"))
	if err != nil {
		t.Fatal(err)
	}
	anchors, err := template.LoadAnchors(filepath.Join(root, "config", "report_anchors.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	g := New(fetch.New(tabular.NewCollector(store), ref), tables, llm.New())
	start = time.Now()
	res, err := g.Run(ctx, tpls["monitoring"], anchors, Options{
		Title:       "海南省防止返贫致贫监测对象情况分析报告",
		Period:      "（2026 年第 31 期）",
		Publisher:   "海南省乡村振兴局",
		DataCutoff:  "2026-08-26",
		SourceFiles: []string{"(第31期)脱贫人口及防止返贫致贫对象周监测情况表0826.xlsx"},
	})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	t.Logf("生成：%d 节成文 / %d 节跳过，耗时 %s", res.Generated, res.Skipped, time.Since(start).Round(time.Second))
	t.Logf("取数：可 SQL 字段 %d，派生 %d，缺失 %d，失败 %d",
		len(res.Plan.ByMethod(plan.MethodSQL)),
		len(res.Plan.ByMethod(plan.MethodDerived)),
		len(res.Plan.ByMethod(plan.MethodMissing)),
		len(res.Failures))

	// 失败按原因归类，便于判断是匹配错还是 SQL 错
	byReason := map[string]int{}
	for _, f := range res.Failures {
		r := f.Reason
		if len(r) > 70 {
			r = r[:70]
		}
		byReason[r]++
	}
	t.Logf("失败原因分布：")
	for r, n := range byReason {
		t.Logf("失败明细 %3d 次 | %s", n, r)
	}

	// 关键字段的取数来源：数字对不上时靠这个定位是匹配错还是聚合错
	t.Logf("关键字段取数来源：")
	for _, f := range res.Plan.Fields {
		if f.Method != plan.MethodSQL {
			continue
		}
		switch f.Key {
		case "脱贫人口户数", "脱贫人口人数", "监测对象总户数", "已消除风险户数":
			t.Logf("  %-12s → %s.%s", f.Key, f.Table, f.Column)
		}
	}

	outDir := filepath.Join(root, "build")
	_ = os.MkdirAll(outDir, 0o755)
	if b, err := docx.RenderWith(res.Document, render.DefaultStyle); err == nil {
		_ = os.WriteFile(filepath.Join(outDir, "real-report.docx"), b, 0o644)
		t.Logf("docx: %d 字节", len(b))
	}
	if b, err := pdf.Render(res.Document, render.DefaultStyle, pdf.Fonts{}); err == nil {
		_ = os.WriteFile(filepath.Join(outDir, "real-report.pdf"), b, 0o644)
		t.Logf("pdf: %d 字节", len(b))
	} else {
		t.Logf("pdf 跳过: %v", err)
	}

	for _, b := range res.Document.Blocks {
		if b.Type == "paragraph" && len(b.Spans) > 0 {
			t.Logf("正文：%.180s", b.Spans[0].Text)
			break
		}
	}
}
