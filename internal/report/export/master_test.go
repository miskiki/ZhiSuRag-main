package export

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExportFromWordMasters(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "config", "analysis_report_templates")
	for _, tc := range []struct{ id, title, font string }{
		{"monitoring", "周监测分析报告", "黑体"},
		{"employment", "就业分析报告", "方正小标宋_GBK"},
		{"bottom_line", "兜底保障分析报告", "方正小标宋简体"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			md := "## 一、总体情况\n\n### （一）指标口径\n\n**重点**与*说明*见[来源](https://example.com/?a=1&b=2)。\n\n| 项目 | 数值 |\n| --- | --- |\n| 核验户数 | 103155 |\n"
			if os.Getenv("REPORT_MASTER_TEST_OUTPUT") != "" {
				md += strings.Repeat("\n核验段落记录统计口径、数据来源和后续工作安排。\n", 30)
			}
			data, err := RenderWithMasters(context.Background(), tc.title, md, "docx", tc.id, dir, "")
			require.NoError(t, err)
			main := documentXML(t, data)
			for _, value := range []string{tc.title, tc.font, "一、总体情况", "（一）指标口径", "103155", "<w:tbl>", "<w:b/>", "<w:i/>", "<w:footerReference", `r:id="rIdReportLink1"`} {
				require.Contains(t, main, value)
			}
			require.NotContains(t, main, "{{")
			require.NotContains(t, main, "一、一、")
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			require.NoError(t, err)
			f, err := z.Open("word/_rels/document.xml.rels")
			require.NoError(t, err)
			defer f.Close()
			rels, err := io.ReadAll(f)
			require.NoError(t, err)
			require.Contains(t, string(rels), `Id="rIdReportLink1"`)
			require.Contains(t, string(rels), `https://example.com/?a=1&amp;b=2`)
			if target := os.Getenv("REPORT_MASTER_TEST_OUTPUT"); target != "" {
				require.NoError(t, os.WriteFile(filepath.Join(target, tc.id+".docx"), data, 0o600))
				pdf, err := RenderWithMasters(context.Background(), tc.title, md, "pdf", tc.id, dir, "/usr/bin/soffice")
				require.NoError(t, err)
				require.True(t, bytes.HasPrefix(pdf, []byte("%PDF-")))
				require.NoError(t, os.WriteFile(filepath.Join(target, tc.id+".pdf"), pdf, 0o600))
			}
		})
	}
}
