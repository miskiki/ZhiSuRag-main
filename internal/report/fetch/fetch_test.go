package fetch

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/source/tabular"
)

const testCSV = "市县,截至目前脱贫户数,截至目前脱贫人数\n海口市,1234,3560\n三亚市,45,120\n"

const (
	anchorTest = "test"
	sqlHouse   = `SELECT SUM("截至目前脱贫户数") AS value FROM "k_d1"`
	sqlPeople  = `SELECT SUM("截至目前脱贫人数") AS value FROM "k_d1"`
)

// setup 建一个真实的 DuckDB 库文件并物化一张表，返回执行器。
func setup(t *testing.T) *Executor {
	t.Helper()
	ctx := context.Background()

	dir := t.TempDir()
	csvPath := filepath.Join(dir, "a.csv")
	if err := os.WriteFile(csvPath, []byte(testCSV), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := tabular.NewStore(filepath.Join(dir, "db"), tabular.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ref := tabular.Ref{TenantID: 1, KnowledgeID: "d1"}
	src := tabular.Source{
		Path: csvPath, FileType: "csv", SHA256: "sha-test", DisplayName: "a.csv",
	}
	if _, err := store.Ensure(ctx, ref, src); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	return New(tabular.NewCollector(store), ref)
}

func TestRunProducesValues(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchorTest, Key: "脱贫户数", Method: plan.MethodSQL, SQL: sqlHouse},
		{Anchor: anchorTest, Key: "脱贫人数", Method: plan.MethodSQL, SQL: sqlPeople},
		{Anchor: anchorTest, Key: "雨露计划补助户数", Method: plan.MethodMissing, Reason: "材料未提供"},
	}}

	res, err := e.Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failures) != 0 {
		t.Fatalf("不应有失败: %+v", res.Failures)
	}
	if v, ok := res.Get(anchorTest, "脱贫户数"); !ok || v != 1279 {
		t.Errorf("脱贫户数 = %v, want 1279", v)
	}
	if v, ok := res.Get(anchorTest, "脱贫人数"); !ok || v != 3680 {
		t.Errorf("脱贫人数 = %v, want 3680", v)
	}
	if len(res.Skipped) != 1 {
		t.Errorf("应有 1 个跳过字段，实际 %d", len(res.Skipped))
	}
	if n := len(res.Ledger.EvidenceList()); n != 2 {
		t.Errorf("证据台账应有 2 条，实际 %d", n)
	}
}

// 单条 SQL 失败不应中断其余字段：报告能写多少写多少。
func TestSingleFailureDoesNotStopOthers(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchorTest, Key: "坏字段", Method: plan.MethodSQL, SQL: `SELECT SUM("不存在的列") FROM "k_d1"`},
		{Anchor: anchorTest, Key: "好字段", Method: plan.MethodSQL, SQL: sqlHouse},
	}}

	res, err := e.Run(context.Background(), p)
	if err != nil {
		t.Fatalf("整体不应失败: %v", err)
	}
	if len(res.Failures) != 1 || res.Failures[0].Field != "坏字段" {
		t.Fatalf("应有 1 条失败且字段为坏字段: %+v", res.Failures)
	}
	if v, _ := res.Get(anchorTest, "好字段"); v != 1279 {
		t.Errorf("后续字段应仍被取值，实际 %v", v)
	}
}

// 多行结果不能当标量用——那意味着聚合没写进 SQL。
func TestMultiRowRejected(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchorTest, Key: "市县", Method: plan.MethodSQL, SQL: `SELECT "市县" FROM "k_d1"`},
	}}

	res, _ := e.Run(context.Background(), p)
	if len(res.Failures) != 1 {
		t.Fatalf("多行结果应失败，实际 %+v", res)
	}
	if res.Failures[0].Reason == "" {
		t.Error("失败必须带原因")
	}
}

// 同一锚点内同名指标取到不同值说明取数口径不一致，必须暴露。
func TestConflictingDuplicateDetected(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchorTest, Key: "户数", Method: plan.MethodSQL, SQL: sqlHouse},
		{Anchor: anchorTest, Key: "户数", Method: plan.MethodSQL, SQL: sqlPeople},
	}}

	res, _ := e.Run(context.Background(), p)
	if len(res.Failures) != 1 {
		t.Fatalf("同名不同值应报冲突，实际 %+v", res)
	}
}

func TestSameValueDuplicateAllowed(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchorTest, Key: "户数", Method: plan.MethodSQL, SQL: sqlHouse},
		{Anchor: anchorTest, Key: "户数", Method: plan.MethodSQL, SQL: sqlHouse},
	}}
	res, _ := e.Run(context.Background(), p)
	if len(res.Failures) != 0 {
		t.Fatalf("同名同值不应报错: %+v", res.Failures)
	}
}

// 不同锚点的同名字段必须互不干扰——「总户数」在脱贫户与监测对象
// 两个锚点里是不同人群，混用会让所有占比失真。
func TestSameFieldNameAcrossAnchorsIsolated(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: "poverty", Key: "总户数", Method: plan.MethodSQL, SQL: sqlHouse},
		{Anchor: "monitor", Key: "总户数", Method: plan.MethodSQL, SQL: sqlPeople},
	}}

	res, _ := e.Run(context.Background(), p)
	if len(res.Failures) != 0 {
		t.Fatalf("跨锚点同名不应冲突: %+v", res.Failures)
	}
	if v, _ := res.Get("poverty", "总户数"); v != 1279 {
		t.Errorf("poverty 总户数 = %v, want 1279", v)
	}
	if v, _ := res.Get("monitor", "总户数"); v != 3680 {
		t.Errorf("monitor 总户数 = %v, want 3680", v)
	}
}

func TestDerivedComputed(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchorTest, Key: "脱贫户数", Method: plan.MethodSQL, SQL: sqlHouse},
		{Anchor: anchorTest, Key: "脱贫人数", Method: plan.MethodSQL, SQL: sqlPeople},
		{
			Anchor: anchorTest, Key: "户均人数", Method: plan.MethodDerived,
			Expr: "{脱贫人数} / {脱贫户数}",
		},
	}}

	res, _ := e.Run(context.Background(), p)
	if len(res.Failures) != 0 {
		t.Fatalf("不应有失败: %+v", res.Failures)
	}
	v, ok := res.Get(anchorTest, "户均人数")
	if !ok {
		t.Fatal("派生字段未计算")
	}
	// 3680 / 1279 ≈ 2.877
	if diff := v - 2.8772; diff > 0.001 || diff < -0.001 {
		t.Errorf("户均人数 = %v, want ≈2.877", v)
	}
}

// 派生字段依赖的基础字段没取到时，必须报错而不是当 0 计算。
func TestDerivedMissingDependency(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{
			Anchor: anchorTest, Key: "占比", Method: plan.MethodDerived,
			Expr: "{不存在的分子} / {不存在的分母} * 100",
		},
	}}

	res, _ := e.Run(context.Background(), p)
	if len(res.Failures) != 1 {
		t.Fatalf("依赖缺失应报失败，实际 %+v", res)
	}
	if _, ok := res.Get(anchorTest, "占比"); ok {
		t.Error("依赖缺失时不应产出值")
	}
}

// 派生字段引用另一个派生字段时，多轮计算必须能收敛。
func TestDerivedChain(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchorTest, Key: "户数", Method: plan.MethodSQL, SQL: sqlHouse},
		{Anchor: anchorTest, Key: "倍数", Method: plan.MethodDerived, Expr: "{户数} * 2"},
		{Anchor: anchorTest, Key: "再翻倍", Method: plan.MethodDerived, Expr: "{倍数} * 2"},
	}}

	res, _ := e.Run(context.Background(), p)
	if len(res.Failures) != 0 {
		t.Fatalf("链式派生应能算完: %+v", res.Failures)
	}
	if v, _ := res.Get(anchorTest, "再翻倍"); v != 1279*4 {
		t.Errorf("再翻倍 = %v, want %d", v, 1279*4)
	}
}

func TestDerivedWithoutExpr(t *testing.T) {
	e := setup(t)
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchorTest, Key: "占比", Method: plan.MethodDerived},
	}}
	res, _ := e.Run(context.Background(), p)
	if len(res.Failures) != 1 {
		t.Fatalf("缺计算式应报失败，实际 %+v", res)
	}
}

func TestEmptyPlan(t *testing.T) {
	e := setup(t)
	res, err := e.Run(context.Background(), plan.Plan{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Values) != 0 || len(res.Failures) != 0 {
		t.Errorf("空计划应返回空结果: %+v", res)
	}
}

func TestCancelledContext(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := e.Run(ctx, plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchorTest, Key: "x", Method: plan.MethodSQL, SQL: `SELECT 1 AS value`},
	}})
	if err == nil {
		t.Error("已取消的 ctx 应返回错误")
	}
}

const percentCSV = "市县,总户数,总人数,四类人员涉及户数,四类人员涉及人数\n" +
	"合计,10000,25000,1234,3085\n"

// 端到端验证占比计算：这是报告里最常见的派生形态，
// 也是「户」「人」混淆最容易出错的地方。
func TestDerivedPercentagesOnRealShape(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "p.csv")
	if err := os.WriteFile(csvPath, []byte(percentCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := tabular.NewStore(filepath.Join(dir, "db"), tabular.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ref := tabular.Ref{TenantID: 1, KnowledgeID: "p1"}
	src := tabular.Source{Path: csvPath, FileType: "csv", SHA256: "sha-p", DisplayName: "p.csv"}
	if _, err := store.Ensure(ctx, ref, src); err != nil {
		t.Fatal(err)
	}
	e := New(tabular.NewCollector(store), ref)

	const anchor = "poverty_population_bundle"
	p := plan.Plan{Fields: []plan.FieldPlan{
		{Anchor: anchor, Key: "总户数", Method: plan.MethodSQL,
			SQL: `SELECT SUM("总户数") AS value FROM "k_p1"`},
		{Anchor: anchor, Key: "总人数", Method: plan.MethodSQL,
			SQL: `SELECT SUM("总人数") AS value FROM "k_p1"`},
		{Anchor: anchor, Key: "四类人员涉及户数", Method: plan.MethodSQL,
			SQL: `SELECT SUM("四类人员涉及户数") AS value FROM "k_p1"`},
		{Anchor: anchor, Key: "四类人员涉及人数", Method: plan.MethodSQL,
			SQL: `SELECT SUM("四类人员涉及人数") AS value FROM "k_p1"`},
		{Anchor: anchor, Key: "四类人员户占比", Method: plan.MethodDerived,
			Expr: "{四类人员涉及户数} / {总户数} * 100"},
		{Anchor: anchor, Key: "四类人员人占比", Method: plan.MethodDerived,
			Expr: "{四类人员涉及人数} / {总人数} * 100"},
	}}

	res, _ := e.Run(ctx, p)
	if len(res.Failures) != 0 {
		t.Fatalf("不应有失败: %+v", res.Failures)
	}
	if v, _ := res.Get(anchor, "四类人员户占比"); v < 12.33 || v > 12.35 {
		t.Errorf("户占比 = %v, want ≈12.34", v)
	}
	if v, _ := res.Get(anchor, "四类人员人占比"); v < 12.33 || v > 12.35 {
		t.Errorf("人占比 = %v, want ≈12.34", v)
	}
}
