package tabular

import (
	"context"
	"strings"
	"testing"
)

// TestValidateReadOnly 覆盖只读校验。这是安全边界，宁可误拒也不能放过。
func TestValidateReadOnly(t *testing.T) {
	allowed := []string{
		`SELECT * FROM t`,
		`select count(*) from "k_d1"`,
		`  SELECT 1  `,
		`WITH x AS (SELECT 1 AS a) SELECT a FROM x`,
		`SELECT * FROM t WHERE name = 'drop table t'`,
		`SELECT * FROM t WHERE note = 'insert into'`,
		`SELECT * FROM t -- 注释里有 delete`,
		`SELECT * FROM t /* update drop */ WHERE 1=1`,
		`SELECT "insert_time" FROM t`,
		`SELECT insert_time FROM t`,
		`SELECT * FROM t LIMIT 10;`,
		`SELECT a, sum(b) FROM t GROUP BY a ORDER BY 2 DESC`,
	}
	for _, sql := range allowed {
		if err := validateReadOnly(sql); err != nil {
			t.Errorf("应放行却拒绝: %q -> %v", sql, err)
		}
	}

	blocked := []string{
		`INSERT INTO t VALUES (1)`,
		`UPDATE t SET a = 1`,
		`DELETE FROM t`,
		`DROP TABLE t`,
		`CREATE TABLE x (a INT)`,
		`ALTER TABLE t ADD COLUMN b INT`,
		`ATTACH 'x.db' AS x`,
		`COPY t TO 'out.csv'`,
		`INSTALL httpfs`,
		`LOAD httpfs`,
		`PRAGMA database_list`,
		`SET enable_external_access=true`,
		`CALL foo()`,
		`TRUNCATE t`,
		`VACUUM`,
		`BEGIN TRANSACTION`,
		`COMMIT`,
		`EXPORT DATABASE 'dir'`,
		`SELECT 1; DROP TABLE t`,
		`SELECT 1;;`,
		`SELECT 1
		 DROP TABLE t`,
		`WITH x AS (SELECT 1) INSERT INTO t SELECT * FROM x`,
		`delete from t`,
		`  /* 前缀注释 */ DELETE FROM t`,
		`SeLeCt 1; DeLeTe FrOm t`,
		`ATTACH DATABASE 'x.db'`,
		`CREATE OR REPLACE TABLE x AS SELECT 1`,
		``,
		`   `,
		`-- 只有注释`,
	}
	for _, sql := range blocked {
		if err := validateReadOnly(sql); err == nil {
			t.Errorf("应拒绝却放行: %q", sql)
		}
	}
}

func TestValidateReadOnlyErrorIsActionable(t *testing.T) {
	err := validateReadOnly(`DELETE FROM t`)
	if err == nil {
		t.Fatal("DELETE 应被拒绝")
	}
	msg := err.Error()
	if !strings.Contains(msg, "DELETE") {
		t.Errorf("错误信息应指出被拦截的关键字，实际: %v", msg)
	}
	if !strings.Contains(msg, "只读") {
		t.Errorf("错误信息应说明只允许只读查询，实际: %v", msg)
	}
}

func TestQueryReturnsRows(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 1, KnowledgeID: "d1"}

	if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha")); err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}

	res, err := s.Query(context.Background(), ref,
		`SELECT 市县, 户数 FROM k_d1 ORDER BY 户数 DESC`, QueryOptions{})
	if err != nil {
		t.Fatalf("Query 失败: %v", err)
	}
	if len(res.Columns) != 2 || res.Columns[0] != "市县" {
		t.Fatalf("列名 = %v, want [市县 户数]", res.Columns)
	}
	if res.RowCount != 2 {
		t.Fatalf("行数 = %d, want 2", res.RowCount)
	}
	if res.Truncated {
		t.Error("行数未超限时不应标记截断")
	}
	// 首行应为户数最大的海口市（1234）
	if got := res.Rows[0][0]; got != "海口市" {
		t.Errorf("首行首列 = %v, want 海口市", got)
	}
}

func TestQueryAggregates(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 1, KnowledgeID: "d1"}
	if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha")); err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}

	// 百分数列入库为小数，聚合结果应是 1.006
	res, err := s.Query(context.Background(), ref,
		`SELECT sum(消除率) AS s, count(*) AS c FROM k_d1`, QueryOptions{})
	if err != nil {
		t.Fatalf("Query 失败: %v", err)
	}
	sum, ok := res.Rows[0][0].(float64)
	if !ok {
		t.Fatalf("sum 类型 = %T, want float64", res.Rows[0][0])
	}
	if sum < 1.005 || sum > 1.007 {
		t.Errorf("sum(消除率) = %v, want ≈1.006", sum)
	}
}

func TestQueryBlocksMutation(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 1, KnowledgeID: "d1"}
	if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha")); err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}

	_, err := s.Query(context.Background(), ref, `DELETE FROM k_d1`, QueryOptions{})
	if err == nil {
		t.Fatal("DELETE 应被拒绝")
	}

	// 确认数据未被破坏
	res, qerr := s.Query(context.Background(), ref, `SELECT count(*) FROM k_d1`, QueryOptions{})
	if qerr != nil {
		t.Fatalf("复核查询失败: %v", qerr)
	}
	if res.Rows[0][0].(int64) != 2 {
		t.Errorf("数据被改动，行数 = %v", res.Rows[0][0])
	}
}

func TestQueryTruncatesAtMaxRows(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 1, KnowledgeID: "d1"}
	if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha")); err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}

	res, err := s.Query(context.Background(), ref, `SELECT * FROM range(100)`, QueryOptions{MaxRows: 10})
	if err != nil {
		t.Fatalf("Query 失败: %v", err)
	}
	if res.RowCount != 10 {
		t.Errorf("行数 = %d, want 10", res.RowCount)
	}
	if !res.Truncated {
		t.Error("超过上限时应标记 Truncated")
	}
}

func TestQueryHonorsCancelledContext(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 1, KnowledgeID: "d1"}
	if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha")); err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Query(ctx, ref, `SELECT 1`, QueryOptions{}); err == nil {
		t.Fatal("已取消的上下文应返回错误")
	}
}

// TestQueryBlocksLocalFileAccess 验证外部访问被关闭。
// 即使模型生成 read_csv('/etc/passwd') 这类语句，也读不到宿主文件。
func TestQueryBlocksLocalFileAccess(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 1, KnowledgeID: "d1"}
	if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha")); err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}

	target := strings.ReplaceAll(dir, `\`, `/`) + "/a.csv"
	_, err := s.Query(context.Background(), ref,
		`SELECT * FROM read_csv('`+target+`')`, QueryOptions{})
	if err == nil {
		t.Fatal("应禁止读取本地文件，实际成功")
	}
}

func TestQueryRejectsUnknownRef(t *testing.T) {
	s := newTestStore(t, 0)
	// 未 Ensure 的文件没有表，查询应报错而不是静默返回空
	_, err := s.Query(context.Background(), Ref{TenantID: 1, KnowledgeID: "nope"},
		`SELECT 1`, QueryOptions{})
	if err == nil {
		t.Fatal("未知库文件应返回错误")
	}
}

// TestQueryNormalizesHugeInt 锁定一个驱动层细节：DuckDB 对 BIGINT 求 sum
// 返回 HUGEINT，驱动给的是 *big.Int。若不归一化，最常用的 sum 会得到一个
// 无法 JSON 序列化、也无法参与数字核验的对象。
func TestQueryNormalizesHugeInt(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 1, KnowledgeID: "d1"}
	if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha")); err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}

	res, err := s.Query(context.Background(), ref, `SELECT sum(户数) FROM k_d1`, QueryOptions{})
	if err != nil {
		t.Fatalf("Query 失败: %v", err)
	}
	got := res.Rows[0][0]
	v, ok := got.(int64)
	if !ok {
		t.Fatalf("sum 结果类型 = %T, want int64", got)
	}
	if v != 1279 {
		t.Errorf("sum = %d, want 1279", v)
	}
}
