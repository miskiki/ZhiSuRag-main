package app

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/llm"
	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/render/docx"
	pdfrender "github.com/Tencent/WeKnora/internal/report/render/pdf"
	"github.com/Tencent/WeKnora/internal/report/template"
	"github.com/stretchr/testify/require"
)

type reportRehearsalWriter struct{}

func (reportRehearsalWriter) Complete(context.Context, string, string) (string, error) {
	return "各地应按同一统计口径开展监测，结合已核验指标研判帮扶重点。", nil
}

func TestTemplateReportsRehearsal(t *testing.T) {
	monitoring := os.Getenv("REPORT_MONITORING_FIXTURE")
	relief := os.Getenv("REPORT_RELIEF_FIXTURE")
	reference := os.Getenv("REPORT_REFERENCE_FIXTURE")
	converter := os.Getenv("REPORT_TEST_PDF_CONVERTER")
	if monitoring == "" || relief == "" || reference == "" || converter == "" {
		t.Skip("set the real workbook, Word reference and PDF converter fixtures")
	}
	root := filepath.Join("..", "..", "..", "config")
	templates, err := template.Load(filepath.Join(root, "report_templates"))
	require.NoError(t, err)
	anchors, err := template.LoadAnchors(filepath.Join(root, "report_anchors.yaml"))
	require.NoError(t, err)
	var model plan.Completer = reportRehearsalWriter{}
	if os.Getenv("REPORT_RUN_LIVE") == "1" {
		model = llm.New()
	}
	for _, scenario := range []struct {
		templateID, material, ext string
		wordChecks                []string
	}{
		{"monitoring", monitoring, "xlsx", []string{"103155", "32180", "10065", "35731", "各月新识别明细", "风险消除率"}},
		{"employment", monitoring, "xlsx", []string{"61518", "252748", "17387", "73461", "6530", "28697", "赣州市7172户", "专项台账"}},
		{"bottom_line", relief, "xls", []string{"206337", "391038", "415400", "736269", "民政新增低保"}},
	} {
		t.Run(scenario.templateID, func(t *testing.T) {
			dir := t.TempDir()
			runner := &pipelineRunner{templates: templates, anchors: anchors, llm: model, referenceDir: reference, pdfConverter: converter}
			fixture := scenario.material
			stats, artifacts, err := runner.Run(context.Background(), Job{
				ID: scenario.templateID, TenantID: 1,
				Request:     Request{TemplateID: scenario.templateID, Title: templates[scenario.templateID].Name, Formats: []string{FormatDocx, FormatPDF}},
				Files:       []MaterialFile{{Path: fixture, Name: filepath.Base(fixture), Ext: scenario.ext, SHA256: "fixture"}},
				SourceFiles: []string{filepath.Base(fixture)},
			}, dir, func(string, int, int) {})
			require.NoError(t, err)
			require.Empty(t, stats.ExportsFailed)
			require.Len(t, artifacts, 2)
			require.Zero(t, stats.Problems)
			if scenario.templateID == "monitoring" {
				require.False(t, stats.NeedsReview)
			}
			if scenario.templateID == "employment" {
				require.True(t, stats.NeedsReview, "weekly workbook lacks the employment specialist ledgers")
			}
			if scenario.templateID == "bottom_line" {
				require.False(t, stats.NeedsReview)
			}
			data, err := os.ReadFile(filepath.Join(dir, "out", FormatDocx))
			require.NoError(t, err)
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			require.NoError(t, err)
			f, err := z.Open("word/document.xml")
			require.NoError(t, err)
			defer f.Close()
			xml, err := io.ReadAll(f)
			require.NoError(t, err)
			require.NotContains(t, string(xml), "{{")
			require.NotContains(t, string(xml), "<w:tbl>")
			require.Contains(t, string(xml), templates[scenario.templateID].DocumentTitle)
			if scenario.templateID == "employment" {
				require.Contains(t, string(xml), "未就业人员情况")
				require.Contains(t, string(xml), "务工回流人员情况")
				require.Contains(t, string(xml), "累计因务工就业不稳再标注户数为46户")
				require.Contains(t, string(xml), "今年因务工就业不稳再标注户数为9户")
				require.Contains(t, string(xml), "赣州市30786户")
			}
			for _, fragment := range scenario.wordChecks {
				require.Contains(t, string(xml), fragment)
			}
			pdf, err := os.ReadFile(filepath.Join(dir, "out", FormatPDF))
			require.NoError(t, err)
			require.True(t, validReportArtifact(FormatPDF, pdf))
			if target := os.Getenv("REPORT_TEST_OUTPUT"); target != "" {
				keep, err := os.MkdirTemp(target, scenario.templateID+"-")
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(filepath.Join(keep, "report.docx"), data, 0o600))
				require.NoError(t, os.WriteFile(filepath.Join(keep, "report.pdf"), pdf, 0o600))
			}
			t.Logf("%s: %+v", scenario.templateID, stats)
		})
	}
}

func TestLongStructuredReportRehearsal(t *testing.T) {
	reference, converter := os.Getenv("REPORT_REFERENCE_FIXTURE"), os.Getenv("REPORT_TEST_PDF_CONVERTER")
	if reference == "" || converter == "" {
		t.Skip("set the Word reference and PDF converter fixtures")
	}
	d := doc.ReportDocument{
		SchemaVersion: doc.SchemaVersion, Structured: true, Title: "长报告容量核验",
		Metadata: doc.Metadata{SourceFiles: []string{"容量测试材料"}},
	}
	for i := 0; i < 16; i++ {
		d.Blocks = append(d.Blocks, doc.Block{Type: doc.BlockParagraph, Spans: []doc.Span{{Text: strings.Repeat("跨页核验段落。", 1000)}}})
	}
	d.Blocks = append(d.Blocks, doc.Block{Type: doc.BlockParagraph, Spans: []doc.Span{{Text: "末段校验标记"}}})
	word, err := docx.RenderReference(d, reference, "monitoring")
	require.NoError(t, err)
	z, err := zip.NewReader(bytes.NewReader(word), int64(len(word)))
	require.NoError(t, err)
	f, err := z.Open("word/document.xml")
	require.NoError(t, err)
	defer f.Close()
	xml, err := io.ReadAll(f)
	require.NoError(t, err)
	require.Equal(t, 16000, strings.Count(string(xml), "跨页核验段落。"))
	require.Contains(t, string(xml), "末段校验标记")
	pdf, err := pdfrender.ConvertDOCX(context.Background(), converter, t.TempDir(), word)
	require.NoError(t, err)
	require.True(t, validReportArtifact(FormatPDF, pdf))
	if target := os.Getenv("REPORT_TEST_OUTPUT"); target != "" {
		keep, err := os.MkdirTemp(target, "long-")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(keep, "report.pdf"), pdf, 0o600))
	}
}
