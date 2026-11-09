package tabular

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLiveRealXLSX 用真实周监测材料验证解析。默认跳过。
//
//	REPORT_LIVE_XLSX=<path> go test ./internal/report/source/tabular/ -run TestLiveRealXLSX -v
func TestLiveRealXLSX(t *testing.T) {
	path := os.Getenv("REPORT_LIVE_XLSX")
	if path == "" {
		t.Skip("未设置 REPORT_LIVE_XLSX")
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("文件不存在: %v", err)
	}

	store := newTestStore(t, 0)
	ref := Ref{TenantID: 1, KnowledgeID: "real"}
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	res, err := store.Ensure(context.Background(), ref, Source{
		Path: path, FileType: ext, SHA256: "real-sha", DisplayName: filepath.Base(path),
	})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	t.Logf("共 %d 张表", len(res.Tables))
	for _, tb := range res.Tables {
		names := make([]string, 0, 6)
		for i, c := range tb.Columns {
			if i >= 6 {
				break
			}
			names = append(names, c.Name)
		}
		t.Logf("  %-18s %6d 行 x %3d 列 | 前几列: %v", tb.Table, tb.Rows, len(tb.Columns), names)
	}
}
