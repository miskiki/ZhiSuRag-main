package fetch

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/source/tabular"
	"github.com/Tencent/WeKnora/internal/report/template"
	"github.com/stretchr/testify/require"
)

func TestMonitoringRealSourceTotals(t *testing.T) {
	path := os.Getenv("REPORT_MONITORING_FIXTURE")
	if path == "" {
		t.Skip("set REPORT_MONITORING_FIXTURE to the original week 31 workbook")
	}
	ctx := context.Background()
	store, err := tabular.NewStore(t.TempDir(), tabular.Options{})
	require.NoError(t, err)
	defer store.Close()
	ref := tabular.Ref{TenantID: 1, KnowledgeID: "monitoring"}
	material, err := store.Ensure(ctx, ref, tabular.Source{
		Path: path, FileType: "xlsx", SHA256: "week31", PreserveTotals: true,
	})
	require.NoError(t, err)
	var tables []plan.Table
	for _, info := range material.Tables {
		table := plan.Table{Table: info.Table, Sheet: info.Sheet, TotalRegion: "江西省", TotalRegions: info.TotalRegions}
		for _, col := range info.Columns {
			table.Columns = append(table.Columns, plan.Column{Name: col.Name, Kind: string(col.Kind)})
		}
		tables = append(tables, table)
	}
	root := filepath.Join("..", "..", "..", "config")
	templates, err := template.Load(filepath.Join(root, "report_templates"))
	require.NoError(t, err)
	anchors, err := template.LoadAnchors(filepath.Join(root, "report_anchors.yaml"))
	require.NoError(t, err)
	p := plan.Build(templates["monitoring"], anchors, tables)
	result, err := New(tabular.NewCollector(store), ref).Run(ctx, p)
	require.NoError(t, err)
	for key, expected := range map[string]float64{
		"overview_bundle.脱贫人口户数":                             765446,
		"elimination_bundle.已消除风险人数":                         269440,
		"uneliminated_time_dist.6个月以内户数":                     8783,
		"uneliminated_time_dist.6个月以内人数":                     35731,
		"high_uneliminated_villages.未消除占比大于等于2percent村数":     156,
		"high_uneliminated_villages.剔除兜底未消除占比大于等于2percent村数": 104,
		"risks_uneliminated.因病户数":                            22679,
		"risks_uneliminated.因病人数":                            84430,
		"measures_total_all.享受帮扶措施总户数":                       103155,
		"measures_total_all.享受帮扶措施户占比":                       99.93,
		"measures_total_all.户均享受帮扶措施数":                       3.7,
		"unelim_assistance.未消除享受帮扶户数":                        32180,
		"new_assistance.新识别享受帮扶户数":                           10065,
		"income_distribution.6000元及以下户数":                     0,
		"income_distribution.10000至13770元户数":                 4201,
	} {
		actual, ok := result.Values[key]
		require.Truef(t, ok, "missing %s; failures: %+v", key, result.Failures)
		require.InDelta(t, expected, actual, 0.00001, key)
	}
	t.Logf("%d values, %d planned gaps, %d failed queries", len(result.Values), len(result.Skipped), len(result.Failures))
	for _, field := range result.Skipped {
		t.Logf("pending %s.%s", field.Anchor, field.Key)
	}
	require.Empty(t, result.Skipped)
	require.Empty(t, result.Failures)
	require.Len(t, result.Tables, 9)
	require.Len(t, result.Tables["identification_bundle.各月新识别明细"].Rows, 8)
	require.Len(t, result.Tables["elimination_bundle.今年各月消除风险明细"].Rows, 8)
	require.Len(t, result.Tables["elimination_bundle.消除率前3设区市"].Rows, 3)
}
