package app

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/llm"
	"github.com/Tencent/WeKnora/internal/report/template"
	"github.com/stretchr/testify/require"
)

type unavailableReportNarrative struct{}

func (unavailableReportNarrative) Complete(context.Context, string, string) (string, error) {
	return "截断的正文片段", llm.ErrOutputLimit
}

func TestMonitoringDraftKeepsEvidenceProseAfterTruncation(t *testing.T) {
	fixture := os.Getenv("REPORT_MONITORING_FIXTURE")
	if fixture == "" {
		t.Skip("set REPORT_MONITORING_FIXTURE to the original week 31 workbook")
	}
	dir := t.TempDir()
	root := filepath.Join("..", "..", "..", "config")
	templates, err := template.Load(filepath.Join(root, "report_templates"))
	require.NoError(t, err)
	anchors, err := template.LoadAnchors(filepath.Join(root, "report_anchors.yaml"))
	require.NoError(t, err)
	runner := &pipelineRunner{templates: templates, anchors: anchors, llm: unavailableReportNarrative{}}
	stats, artifacts, err := runner.Run(context.Background(), Job{
		ID: "monitoring", TenantID: 1,
		Request:     Request{TemplateID: "monitoring", Title: "江西省第31期周监测分析报告", Region: "江西省", Formats: []string{FormatDocx}},
		Files:       []MaterialFile{{Path: fixture, Name: filepath.Base(fixture), Ext: "xlsx", SHA256: "week31"}},
		SourceFiles: []string{filepath.Base(fixture)},
	}, dir, func(string, int, int) {})
	require.NoError(t, err)
	require.True(t, stats.NeedsReview)
	require.Zero(t, stats.Problems)
	require.Positive(t, stats.SectionsPending)
	require.Len(t, artifacts, 1)
	require.Contains(t, artifacts[0].Name, "待核验")
	data, err := os.ReadFile(filepath.Join(dir, "out", FormatDocx))
	require.NoError(t, err)
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	f, err := z.Open("word/document.xml")
	require.NoError(t, err)
	defer f.Close()
	xml, err := io.ReadAll(f)
	require.NoError(t, err)
	for _, fragment := range []string{"待核验稿", "数据监测需要重点关注方面", "103155", "32180", "10065", "8783", "35731", "6000元及以下户数", "6000元及以下户数为0户"} {
		require.Contains(t, string(xml), fragment)
	}
	require.NotContains(t, string(xml), "截断的正文片段")
	require.NotContains(t, string(xml), "<w:tbl>")
}
