package tabular

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// newTestStore 建一个临时目录下的 Store，测试结束自动关闭连接。
// Windows 上不关连接会残留文件句柄，导致 TempDir 清理失败。
func newTestStore(t *testing.T, maxOpen int) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir(), Options{MaxOpen: maxOpen})
	if err != nil {
		t.Fatalf("NewStore 失败: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close 失败: %v", err)
		}
	})
	return s
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("写临时文件失败: %v", err)
	}
	return p
}

func csvSource(t *testing.T, dir, name, content, sha string) Source {
	t.Helper()
	return Source{Path: writeFile(t, dir, name, content), FileType: "csv", SHA256: sha, DisplayName: name}
}

const sampleCSV = "市县,户数,消除率,统计期\n海口市,\"1,234\",12%,2026-08-26\n三亚市,\"45\",88.6%,2026-08-27\n"

func TestEnsureCreatesTable(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 10000, KnowledgeID: "d1-abc"}

	res, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha-1"))
	if err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}
	if !res.Rebuilt {
		t.Error("首次 Ensure 应标记为重建")
	}
	if len(res.Tables) != 1 {
		t.Fatalf("表数量 = %d, want 1", len(res.Tables))
	}

	tb := res.Tables[0]
	if tb.Rows != 2 {
		t.Errorf("行数 = %d, want 2", tb.Rows)
	}
	wantKinds := []Kind{KindText, KindInteger, KindPercent, KindDate}
	for i, c := range tb.Columns {
		if c.Kind != wantKinds[i] {
			t.Errorf("列 %q kind = %q, want %q", c.Name, c.Kind, wantKinds[i])
		}
	}
}

func TestEnsureReusesWhenHashUnchanged(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 10000, KnowledgeID: "d1"}
	src := csvSource(t, dir, "a.csv", sampleCSV, "sha-1")

	if _, err := s.Ensure(context.Background(), ref, src); err != nil {
		t.Fatalf("首次 Ensure 失败: %v", err)
	}
	res, err := s.Ensure(context.Background(), ref, src)
	if err != nil {
		t.Fatalf("二次 Ensure 失败: %v", err)
	}
	if res.Rebuilt {
		t.Error("指纹未变时不应重建")
	}
	if len(res.Tables) != 1 || res.Tables[0].Rows != 2 {
		t.Errorf("复用结果不正确: %+v", res.Tables)
	}
	// 章程 S2-2 验收：二次访问不重建且耗时 <= 5s。
	if res.ElapsedMs > 5000 {
		t.Errorf("复用耗时 %dms，超过 5s 验收线", res.ElapsedMs)
	}
}

func TestEnsureRebuildsOnHashChange(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	ref := Ref{TenantID: 10000, KnowledgeID: "d1"}

	if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha-1")); err != nil {
		t.Fatalf("首次 Ensure 失败: %v", err)
	}

	longer := sampleCSV + "儋州市,10,50%,2026-08-28\n"
	res, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", longer, "sha-2"))
	if err != nil {
		t.Fatalf("二次 Ensure 失败: %v", err)
	}
	if !res.Rebuilt {
		t.Error("指纹变化时应重建")
	}
	if res.Tables[0].Rows != 3 {
		t.Errorf("重建后行数 = %d, want 3", res.Tables[0].Rows)
	}
}

func TestEnsureSeparatesTenants(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)

	for _, tenant := range []uint64{10000, 20000} {
		ref := Ref{TenantID: tenant, KnowledgeID: "d1"}
		if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, "a.csv", sampleCSV, "sha-1")); err != nil {
			t.Fatalf("租户 %d Ensure 失败: %v", tenant, err)
		}
		p := s.dbPath(ref)
		if _, err := os.Stat(p); err != nil {
			t.Errorf("租户 %d 的库文件不存在: %v", tenant, err)
		}
	}

	if s.dbPath(Ref{TenantID: 10000, KnowledgeID: "d1"}) == s.dbPath(Ref{TenantID: 20000, KnowledgeID: "d1"}) {
		t.Error("不同租户的库文件路径不应相同")
	}
}

func TestEnsureRejectsUnsupportedType(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	src := Source{Path: writeFile(t, dir, "a.txt", "x"), FileType: "txt", SHA256: "sha"}
	_, err := s.Ensure(context.Background(), Ref{TenantID: 1, KnowledgeID: "d1"}, src)
	if err == nil || !strings.Contains(err.Error(), "不支持的文件类型") {
		t.Fatalf("期望不支持类型错误，实际: %v", err)
	}
}

func TestEnsureRejectsHeaderOnlyCSV(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	_, err := s.Ensure(context.Background(), Ref{TenantID: 1, KnowledgeID: "d1"},
		csvSource(t, dir, "a.csv", "市县,户数\n", "sha"))
	if err == nil || !strings.Contains(err.Error(), "没有数据行") {
		t.Fatalf("期望无数据行错误，实际: %v", err)
	}
}

func TestEnsureRequiresSHA(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	_, err := s.Ensure(context.Background(), Ref{TenantID: 1, KnowledgeID: "d1"},
		Source{Path: writeFile(t, dir, "a.csv", sampleCSV), FileType: "csv"})
	if err == nil || !strings.Contains(err.Error(), "指纹") {
		t.Fatalf("期望缺少指纹错误，实际: %v", err)
	}
}

func TestCSVHandlesBOMAndSemicolon(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)
	content := "\xEF\xBB\xBF市县;户数\n海口市;123\n三亚市;45\n"

	res, err := s.Ensure(context.Background(), Ref{TenantID: 1, KnowledgeID: "d1"},
		csvSource(t, dir, "a.csv", content, "sha"))
	if err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}
	cols := res.Tables[0].Columns
	if len(cols) != 2 {
		t.Fatalf("列数 = %d, want 2（分号未被识别为分隔符）", len(cols))
	}
	if cols[0].Name != "市县" {
		t.Errorf("首列名 = %q, want 市县（BOM 未去除）", cols[0].Name)
	}
	if cols[1].Kind != KindInteger {
		t.Errorf("户数列 kind = %q, want %q", cols[1].Kind, KindInteger)
	}
}

func TestCSVHandlesGBK(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)

	// "市县,户数\n海口市,123\n" 的 GBK 编码
	gbk := []byte{
		0xCA, 0xD0, 0xCF, 0xD8, 0x2C, 0xBB, 0xA7, 0xCA, 0xFD, 0x0A,
		0xBA, 0xA3, 0xBF, 0xDA, 0xCA, 0xD0, 0x2C, 0x31, 0x32, 0x33, 0x0A,
	}
	p := filepath.Join(dir, "gbk.csv")
	if err := os.WriteFile(p, gbk, 0o600); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}

	res, err := s.Ensure(context.Background(), Ref{TenantID: 1, KnowledgeID: "d1"},
		Source{Path: p, FileType: "csv", SHA256: "sha"})
	if err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}
	if got := res.Tables[0].Columns[0].Name; got != "市县" {
		t.Errorf("首列名 = %q, want 市县（GBK 未正确解码）", got)
	}
}

func TestXLSXMultiSheetAndTitleRow(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 0)

	path := filepath.Join(dir, "book.xlsx")
	f := excelize.NewFile()
	// 第一张表：上方有一行合并标题，应被跳过
	if err := f.SetSheetName("Sheet1", "脱贫人口"); err != nil {
		t.Fatal(err)
	}
	f.SetCellValue("脱贫人口", "A1", "2026年第31期数据材料")
	f.SetCellValue("脱贫人口", "A2", "市县")
	f.SetCellValue("脱贫人口", "B2", "户数")
	f.SetCellValue("脱贫人口", "A3", "海口市")
	f.SetCellValue("脱贫人口", "B3", 123)
	f.SetCellValue("脱贫人口", "A4", "三亚市")
	f.SetCellValue("脱贫人口", "B4", 45)

	// 第二张表：结构不同，应成为独立表
	if _, err := f.NewSheet("风险消除"); err != nil {
		t.Fatal(err)
	}
	f.SetCellValue("风险消除", "A1", "风险类型")
	f.SetCellValue("风险消除", "B1", "户数")
	f.SetCellValue("风险消除", "A2", "因病")
	f.SetCellValue("风险消除", "B2", 88)
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("保存 xlsx 失败: %v", err)
	}

	res, err := s.Ensure(context.Background(), Ref{TenantID: 1, KnowledgeID: "d1"},
		Source{Path: path, FileType: "xlsx", SHA256: "sha"})
	if err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}
	if len(res.Tables) != 2 {
		t.Fatalf("表数量 = %d, want 2（多工作表应各自成表）", len(res.Tables))
	}
	for _, tb := range res.Tables {
		if tb.Columns[0].Name == "2026年第31期数据材料" {
			t.Errorf("表 %s 把标题行当成了表头", tb.Table)
		}
	}
}

func TestLRUEvictsOldest(t *testing.T) {
	dir := t.TempDir()
	s := newTestStore(t, 1)

	for i, id := range []string{"d1", "d2"} {
		ref := Ref{TenantID: 1, KnowledgeID: id}
		if _, err := s.Ensure(context.Background(), ref, csvSource(t, dir, id+".csv", sampleCSV, "sha")); err != nil {
			t.Fatalf("Ensure %s 失败: %v", id, err)
		}
		if got, want := s.OpenCount(), 1; got != want {
			t.Errorf("第 %d 次 Ensure 后 OpenCount = %d, want %d", i+1, got, want)
		}
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Ensure(context.Background(), Ref{TenantID: 1, KnowledgeID: "d1"},
		csvSource(t, dir, "a.csv", sampleCSV, "sha")); err != nil {
		t.Fatalf("Ensure 失败: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("首次 Close 失败: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("二次 Close 失败: %v", err)
	}
	if s.OpenCount() != 0 {
		t.Errorf("Close 后 OpenCount = %d, want 0", s.OpenCount())
	}
}
