package tabular

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// 真实周监测材料的表头是三层：
//
//	R1  表1 总体情况
//	R2  市 | 县 | 脱贫户        | 防止返贫致贫对象
//	R3     |    |              | 防止返贫致贫对象合计 | 由脱贫户纳入
//	R4     |    | 户数 | 人数   | 户数 | 人数
//	R5  江西省 | 合计 | 1418 | 5657 | ...
//
// 只取第一行会把 R2 当表头，R3/R4 变成数据行，所有数值列丢失。
func TestMergeMultiLevelHeader(t *testing.T) {
	headerRows := [][]string{
		{"市", "县", "脱贫户", "", "防止返贫致贫对象", ""},
		{"", "", "", "", "防止返贫致贫对象合计", "由脱贫户纳入"},
		{"", "", "户数", "人数", "户数", "户数"},
	}
	got := mergeHeaders(headerRows)
	want := []string{"市", "县", "脱贫户户数", "人数", "防止返贫致贫对象合计户数", "由脱贫户纳入户数"}

	if len(got) != len(want) {
		t.Fatalf("列数 %d，期望 %d：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 列 = %q，期望 %q", i+1, got[i], want[i])
		}
	}
}

func TestMergeHeadersDedupesNested(t *testing.T) {
	// 下层值包含上层值时替换而非叠加，否则会出现「防止返贫致贫对象防止返贫致贫对象合计」
	got := mergeHeaders([][]string{
		{"防止返贫致贫对象"},
		{"防止返贫致贫对象合计"},
		{"户数"},
	})
	if got[0] != "防止返贫致贫对象合计户数" {
		t.Errorf("得到 %q", got[0])
	}
}

func TestIsDataRow(t *testing.T) {
	cases := []struct {
		row  []string
		want bool
	}{
		{[]string{"江西省", "合计", "1418", "5657", "443"}, true},
		{[]string{"户数", "人数", "占比", "", ""}, false},
		{[]string{"市", "县", "", "", ""}, false},
		{[]string{"", "", "", "", ""}, false},
		// 文本多、数值少的行仍应判为数据行
		{[]string{"海口市", "龙华区", "甲村", "123", "", ""}, true},
	}
	for _, c := range cases {
		if got := isDataRow(c.row); got != c.want {
			t.Errorf("isDataRow(%v) = %v, want %v", c.row, got, c.want)
		}
	}
}

// 合并单元格只有左上角有值，必须填充到整个区域，否则列名全丢。
func TestFillMergedCells(t *testing.T) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sh := "Sheet1"
	_ = f.SetCellValue(sh, "A1", "表1 总体情况")
	_ = f.MergeCell(sh, "A1", "D1")
	_ = f.SetCellValue(sh, "A2", "市")
	_ = f.SetCellValue(sh, "B2", "县")
	_ = f.SetCellValue(sh, "C2", "脱贫户")
	_ = f.MergeCell(sh, "C2", "D2")
	_ = f.SetCellValue(sh, "C3", "户数")
	_ = f.SetCellValue(sh, "A4", "甲市")
	_ = f.SetCellValue(sh, "B4", "合计")
	_ = f.SetCellValue(sh, "C4", "100")
	_ = f.SetCellValue(sh, "D4", "250")

	p := filepath.Join(t.TempDir(), "m.xlsx")
	if err := f.SaveAs(p); err != nil {
		t.Fatal(err)
	}

	sheets, err := loadXLSX(p)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(sheets) != 1 {
		t.Fatalf("应得 1 张表，实际 %d", len(sheets))
	}
	got := sheets[0].Headers
	// 合并的 C2:D2 应填充为「脱贫户」，C3 的「户数」应叠加上去
	if len(got) < 3 || got[2] != "脱贫户户数" {
		t.Errorf("表头 = %v，第 3 列应为「脱贫户户数」", got)
	}
	if len(sheets[0].Rows) != 1 {
		t.Errorf("数据应为 1 行，实际 %d", len(sheets[0].Rows))
	}
}

// 真实周监测表同时含省合计、市合计、县明细三层，SUM 会把三层相加。
// 实测湖南省数据放大三倍（76 万 → 230 万），必须剔除。
func TestDropTotalRows(t *testing.T) {
	rows := [][]string{
		{"江西省", "江西省（合计）", "765446"},
		{"南昌市", "南昌市（合计）", "16446"},
		{"南昌市", "南昌县", "4288"},
		{"南昌市", "新建区", "3426"},
		{"上饶市", "万年县", "6634"},
	}
	got := dropTotalRows(rows)
	if len(got) != 3 {
		t.Fatalf("应保留 3 行明细，实际 %d: %v", len(got), got)
	}
	for _, r := range got {
		if isTotalRow(r) {
			t.Errorf("合计行未被剔除: %v", r)
		}
	}
}

// 整张表都是合计行（本身就是汇总表）时必须原样保留，否则表会变空。
func TestDropTotalRowsKeepsSummaryOnly(t *testing.T) {
	rows := [][]string{
		{"甲市", "合计", "100"},
		{"乙市", "合计", "200"},
	}
	got := dropTotalRows(rows)
	if len(got) != 2 {
		t.Errorf("汇总表应原样保留，实际 %d 行", len(got))
	}
}

func TestIsTotalRow(t *testing.T) {
	cases := []struct {
		row  []string
		want bool
	}{
		{[]string{"江西省", "江西省（合计）", "765446"}, true},
		{[]string{"南昌市", "小计", "1"}, true},
		{[]string{"南昌市", "南昌县", "4288"}, false},
		{[]string{"", "", ""}, false},
		// 地名里含"合"字但不是合计行
		{[]string{"合肥市", "肥东县", "100"}, false},
	}
	for _, c := range cases {
		if got := isTotalRow(c.row); got != c.want {
			t.Errorf("isTotalRow(%v) = %v, want %v", c.row, got, c.want)
		}
	}
}

// .xls 的单元测试：真实文件不便入库，这里只覆盖错误路径。
// 正常解析由 live 测试（REPORT_LIVE_XLSX）覆盖。
func TestLoadXLSErrors(t *testing.T) {
	if _, err := loadXLS(filepath.Join(t.TempDir(), "nope.xls")); err == nil {
		t.Error("不存在的文件应报错")
	}

	// 把 xlsx 内容伪装成 xls：不能静默返回空表
	bad := filepath.Join(t.TempDir(), "fake.xls")
	if err := os.WriteFile(bad, []byte("PK\x03\x04 this is actually a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadXLS(bad); err == nil {
		t.Error("非法内容应报错，不能返回空结果")
	}
}

// loadSheets 必须把 .xls 路由到 loadXLS，而不是继续报"不支持"。
func TestLoadSheetsRoutesXLS(t *testing.T) {
	_, err := loadSheets(Source{Path: "/tmp/x.xls", FileType: "xls", SHA256: "s"})
	if err == nil {
		t.Skip("文件不存在时应报错，此处仅确认不被判为不支持格式")
	}
	if strings.Contains(err.Error(), "暂不支持") {
		t.Error(".xls 不应再被判为不支持的格式")
	}
}
