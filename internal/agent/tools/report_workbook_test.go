package tools

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/source/tabular"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestReportWorkbookQueriesNormalizedWorksheet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.xlsx")
	writeWorkbook(t, path, map[string][][]any{
		"表1": {{"监测总体情况"}, {"地区", "脱贫户"}, {"地区", "户数"}, {"合计", 120}, {"甲县", 70}, {"乙县", 50}},
		"表2": {{"就业情况"}, {"地区", "就业人数"}, {"合计", 90}},
	}, []string{"表1", "表2"})
	ctx := context.Background()
	sheets, err := tabular.ReadReportWorkbook(ctx, path)
	require.NoError(t, err)
	require.Len(t, sheets, 2)
	db, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	defer db.Close()
	knowledge := &types.Knowledge{ID: "fixture", FileType: "xlsx"}
	tool := &DataAnalysisTool{db: db, knowledgeService: &scopeKnowledgeService{knowledge: knowledge}}
	tool.UseReportWorkbook()
	tool.reportWorkbook.workbooks[knowledge.ID] = sheets
	defer tool.Cleanup(ctx)

	list, err := tool.describeReportWorkbook(ctx, knowledge, "")
	require.NoError(t, err)
	require.Contains(t, list, `"表1": 监测总体情况 (3 data rows)`)
	schema, err := tool.describeReportWorkbook(ctx, knowledge, "表1")
	require.NoError(t, err)
	require.Contains(t, schema, "脱贫户户数")
	require.NotContains(t, schema, "就业人数")
	result, err := tool.Execute(ctx, []byte(`{"knowledge_id":"fixture","sheet_name":"表1","sql":"SELECT \"脱贫户户数\" FROM report_sheet WHERE \"地区\" = '合计'"}`))
	require.NoError(t, err)
	require.True(t, result.Success)
	require.Contains(t, result.Output, "120")
	result, err = tool.Execute(ctx, []byte(`{"knowledge_id":"fixture","sql":"SELECT \"就业人数\" FROM \"表2\" WHERE \"地区\" = '合计'"}`))
	require.NoError(t, err)
	require.True(t, result.Success)
	require.Contains(t, result.Output, "90")
}
