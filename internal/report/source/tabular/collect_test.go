package tabular

import (
	"context"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/source"
)

func setupCollected(t *testing.T) (*Collector, Ref) {
	t.Helper()
	dir := t.TempDir()
	store := newTestStore(t, 0)
	ref := Ref{TenantID: 1, KnowledgeID: "d1"}
	if _, err := store.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha")); err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}
	return NewCollector(store), ref
}

func TestCollectProducesEvidenceWithResultSet(t *testing.T) {
	c, ref := setupCollected(t)

	res, ev, err := c.Collect(context.Background(), ref, "q1",
		`SELECT 市县, 户数 FROM k_d1 ORDER BY 户数 DESC`, QueryOptions{})
	if err != nil {
		t.Fatalf("Collect 失败: %v", err)
	}
	if res.RowCount != 2 {
		t.Fatalf("结果行数 = %d, want 2", res.RowCount)
	}
	if ev.Kind != source.EvidenceSQL {
		t.Errorf("证据类型 = %q, want %q", ev.Kind, source.EvidenceSQL)
	}
	if ev.QueryID != "q1" {
		t.Errorf("查询编号 = %q, want q1", ev.QueryID)
	}
	if ev.SQL == "" {
		t.Error("证据应保留 SQL 原文以便重放")
	}
	if len(ev.ResultRows) != 2 || len(ev.ResultColumns) != 2 {
		t.Errorf("结果集未写入证据: cols=%d rows=%d", len(ev.ResultColumns), len(ev.ResultRows))
	}
	if ev.Value != nil {
		t.Error("多行结果不应设置标量值")
	}
	if err := ev.Validate(); err != nil {
		t.Errorf("证据应合法: %v", err)
	}
}

func TestCollectAggregateSetsScalarValue(t *testing.T) {
	c, ref := setupCollected(t)

	_, ev, err := c.Collect(context.Background(), ref, "q2",
		`SELECT sum(户数) AS 总户数 FROM k_d1`, QueryOptions{})
	if err != nil {
		t.Fatalf("Collect 失败: %v", err)
	}
	if ev.Value == nil {
		t.Fatal("单行单列结果应设置标量值")
	}
	if *ev.Value != 1279 { // 1234 + 45
		t.Errorf("标量值 = %v, want 1279", *ev.Value)
	}
	if ev.Column != "总户数" {
		t.Errorf("列名 = %q, want 总户数", ev.Column)
	}
}

func TestScalarByColumn(t *testing.T) {
	c, ref := setupCollected(t)
	res, _, err := c.Collect(context.Background(), ref, "q3",
		`SELECT count(*) AS c, sum(户数) AS s FROM k_d1`, QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := ScalarByColumn(res)
	if err != nil {
		t.Fatalf("ScalarByColumn 失败: %v", err)
	}
	if got["c"] != 2 || got["s"] != 1279 {
		t.Errorf("标量集合 = %v, want c=2 s=1279", got)
	}
}

func TestScalarByColumnRejectsMultiRow(t *testing.T) {
	c, ref := setupCollected(t)
	res, _, err := c.Collect(context.Background(), ref, "q4",
		`SELECT 市县, 户数 FROM k_d1`, QueryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ScalarByColumn(res); err == nil {
		t.Fatal("多行结果调用 ScalarByColumn 应报错")
	} else if !strings.Contains(err.Error(), "聚合") {
		t.Errorf("错误信息应提示在 SQL 中聚合，实际: %v", err)
	}
}

func TestCollectRequiresQueryID(t *testing.T) {
	c, ref := setupCollected(t)
	if _, _, err := c.Collect(context.Background(), ref, "", `SELECT 1`, QueryOptions{}); err == nil {
		t.Fatal("缺少查询编号应报错")
	}
}

func TestCollectPropagatesQueryError(t *testing.T) {
	c, ref := setupCollected(t)
	if _, _, err := c.Collect(context.Background(), ref, "q5", `DELETE FROM k_d1`, QueryOptions{}); err == nil {
		t.Fatal("危险语句应被拒绝")
	}
}

func TestEvidenceValidateRejectsRaggedResultSet(t *testing.T) {
	ev := source.Evidence{
		Kind:          source.EvidenceSQL,
		QueryID:       "q1",
		SQL:           "SELECT 1",
		ResultColumns: []string{"a", "b"},
		ResultRows:    [][]interface{}{{1}},
	}
	if err := ev.Validate(); err == nil {
		t.Fatal("结果行列数与列名不符应被拒绝")
	}
}
