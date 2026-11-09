package generate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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

// liveCSV 是一份贴近真实的周监测材料：人口规模 + 风险消除两组指标。
const liveCSV = "市县,截至目前脱贫户数,截至目前脱贫人数,监测对象户数,监测对象人数," +
	"已消除风险户数,已消除风险人数,未消除风险户数,未消除风险人数," +
	"帮扶消除户数,帮扶消除人数,自然消除户数,自然消除人数\n" +
	"海口市,98765,251600,24800,62600,21000,53000,3800,9600,12000,31000,9000,22000\n" +
	"三亚市,45000,118000,12000,30000,10000,25000,2000,5000,6000,15000,4000,10000\n"

func liveTables() []plan.Table {
	cols := []plan.Column{
		{Name: "市县", Kind: "text"},
		{Name: "截至目前脱贫户数", Kind: "integer"},
		{Name: "截至目前脱贫人数", Kind: "integer"},
		{Name: "监测对象户数", Kind: "integer"},
		{Name: "监测对象人数", Kind: "integer"},
		{Name: "已消除风险户数", Kind: "integer"},
		{Name: "已消除风险人数", Kind: "integer"},
		{Name: "未消除风险户数", Kind: "integer"},
		{Name: "未消除风险人数", Kind: "integer"},
		{Name: "帮扶消除户数", Kind: "integer"},
		{Name: "帮扶消除人数", Kind: "integer"},
		{Name: "自然消除户数", Kind: "integer"},
		{Name: "自然消除人数", Kind: "integer"},
	}
	return []plan.Table{{Table: "k_live", Sheet: "脱贫户和监测对象情况", Columns: cols}}
}

// TestLiveGenerateReport 端到端生成一份真实报告并渲染为 docx / pdf。
// 默认跳过，需本机模型服务。
//
//	REPORT_LLM_LIVE=1 go test ./internal/report/generate/ -run TestLiveGenerateReport -v
func TestLiveGenerateReport(t *testing.T) {
	if os.Getenv("REPORT_LLM_LIVE") == "" {
		t.Skip("设置 REPORT_LLM_LIVE=1 才执行真实模型调用")
	}

	ctx := context.Background()
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "live.csv")
	if err := os.WriteFile(csvPath, []byte(liveCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := tabular.NewStore(filepath.Join(dir, "db"), tabular.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	ref := tabular.Ref{TenantID: 1, KnowledgeID: "live"}
	if _, err := store.Ensure(ctx, ref, tabular.Source{
		Path: csvPath, FileType: "csv", SHA256: "sha-live", DisplayName: "材料一.csv",
	}); err != nil {
		t.Fatal(err)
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

	tables := liveTables()
	g := New(fetch.New(tabular.NewCollector(store), ref), tables, llm.New())

	start := time.Now()
	res, err := g.Run(ctx, tpls["monitoring"], anchors, Options{
		Title:       "防止返贫致贫监测对象情况分析报告",
		Period:      "（2026 年第 31 期）",
		Publisher:   "县乡村振兴局",
		DataCutoff:  "2026-08-26",
		SourceFiles: []string{"材料一.csv"},
	})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	t.Logf("生成完成：%d 节成文 / %d 节跳过，耗时 %s",
		res.Generated, res.Skipped, time.Since(start).Round(time.Second))

	if err := res.Document.Validate(); err != nil {
		t.Fatalf("文档不合法: %v", err)
	}

	outDir := filepath.Join(root, "build")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	docxData, err := docx.RenderWith(res.Document, render.DefaultStyle)
	if err != nil {
		t.Fatalf("docx 渲染失败: %v", err)
	}
	docxPath := filepath.Join(outDir, "live-report.docx")
	if err := os.WriteFile(docxPath, docxData, 0o644); err != nil {
		t.Fatal(err)
	}

	pdfData, err := pdf.Render(res.Document, render.DefaultStyle, pdf.Fonts{})
	if err != nil {
		t.Logf("PDF 渲染跳过（可能缺少中文字体）: %v", err)
	} else {
		pdfPath := filepath.Join(outDir, "live-report.pdf")
		if err := os.WriteFile(pdfPath, pdfData, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("已产出 %s（%d 字节）", pdfPath, len(pdfData))
	}

	t.Logf("已产出 %s（%d 字节）", docxPath, len(docxData))

	// 打印正文片段供人工判断成文质量
	shown := 0
	for _, b := range res.Document.Blocks {
		if b.Type != "paragraph" || len(b.Spans) == 0 || shown >= 2 {
			continue
		}
		var sb strings.Builder
		for _, sp := range b.Spans {
			sb.WriteString(sp.Text)
		}
		t.Logf("正文片段：%.220s", sb.String())
		shown++
	}
}
