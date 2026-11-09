package docx

import (
	"strings"
	"testing"
)

// TestBodyTypographyMatchesSpec 锁定版式规范 v1 的正文参数。
// 这三项是本项目最容易悄悄改错、又最影响观感的数字。
func TestBodyTypographyMatchesSpec(t *testing.T) {
	docXML := zipEntry(t, mustRender(t, sampleDoc()), "word/document.xml")

	if !strings.Contains(docXML, `<w:spacing w:line="600" w:lineRule="exact"/>`) {
		t.Error("正文行距应为固定 30 磅（line=600 lineRule=exact）")
	}
	if !strings.Contains(docXML, `<w:sz w:val="32"/>`) {
		t.Error("正文字号应为三号 16 磅（sz=32）")
	}
	if !strings.Contains(docXML, `w:firstLine="640" w:firstLineChars="200"`) {
		t.Error("正文应有首行缩进 2 字符（640 twips）")
	}

	styles := zipEntry(t, mustRender(t, sampleDoc()), "word/styles.xml")
	if !strings.Contains(styles, `w:eastAsia="仿宋_GB2312"`) {
		t.Error("样式应声明仿宋_GB2312 为东亚字体")
	}
}

func TestPageGeometryMatchesSpec(t *testing.T) {
	docXML := zipEntry(t, mustRender(t, sampleDoc()), "word/document.xml")

	for _, want := range []string{
		`<w:pgSz w:w="11906" w:h="16838"/>`,
		`w:top="1440" w:right="1800" w:bottom="1440" w:left="1800"`,
		`w:header="851" w:footer="992"`,
	} {
		if !strings.Contains(docXML, want) {
			t.Errorf("页面设置缺少 %q", want)
		}
	}
}

func TestColumnWidthsWeightedByContent(t *testing.T) {
	headers := []string{"市县", "防止返贫致贫对象累计识别户数", "备注"}
	rows := [][]string{
		{"海口市", "12345", "无"},
		{"三亚市", "8765", "无"},
	}
	usable := 8306
	widths := columnWidths(headers, rows, usable)

	if len(widths) != 3 {
		t.Fatalf("列数 = %d", len(widths))
	}
	sum := 0
	for _, w := range widths {
		sum += w
	}
	if sum != usable {
		t.Errorf("列宽之和 = %d, want %d（必须严格等于版心宽度）", sum, usable)
	}
	// 长表头列应显著宽于短列
	if widths[1] <= widths[0] || widths[1] <= widths[2] {
		t.Errorf("长内容列未获得更大宽度: %v", widths)
	}
	for i, w := range widths {
		if w < minColumnWidth {
			t.Errorf("第 %d 列宽 %d 低于下限 %d", i, w, minColumnWidth)
		}
	}
}

func TestColumnWidthsRespectMinimum(t *testing.T) {
	// 一列内容极长、其余极短：短列不得被压到下限以下
	headers := []string{"A", "B"}
	long := strings.Repeat("很长的内容", 40)
	widths := columnWidths(headers, [][]string{{"x", long}}, 8306)

	for i, w := range widths {
		if w < minColumnWidth {
			t.Errorf("第 %d 列宽 %d 低于下限", i, w)
		}
	}
	if widths[0]+widths[1] != 8306 {
		t.Errorf("总宽 = %d, want 8306", widths[0]+widths[1])
	}
}

func TestColumnWidthsManyColumnsFallback(t *testing.T) {
	// 20 列时下限之和会超过版心，必须退回等分而不是溢出
	headers := make([]string, 20)
	row := make([]string, 20)
	for i := range headers {
		headers[i] = "列表头"
		row[i] = "值"
	}
	widths := columnWidths(headers, [][]string{row}, 8306)

	sum := 0
	for _, w := range widths {
		sum += w
	}
	if sum != 8306 {
		t.Errorf("多列时总宽 = %d, want 8306", sum)
	}
}

func TestDisplayWidth(t *testing.T) {
	for s, want := range map[string]int{
		"abc":   3,
		"市县":    4,
		"12.35": 5,
		"万户12":  6,
		"":      0,
	} {
		if got := displayWidth(s); got != want {
			t.Errorf("displayWidth(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestCellAlignByContent(t *testing.T) {
	cases := []struct {
		text   string
		header bool
		want   string
	}{
		{"户数", true, "center"},
		{"12345", false, "right"},
		{"12.3%", false, "right"},
		{"1,234", false, "right"},
		{"-5", false, "right"},
		{"海口市", false, "center"},
		{"海南省乡村振兴局统计处", false, "left"},
	}
	for _, tc := range cases {
		if got := cellAlign(tc.text, tc.header); got != tc.want {
			t.Errorf("cellAlign(%q, %v) = %q, want %q", tc.text, tc.header, got, tc.want)
		}
	}
}

func TestTableGridSumsToUsableWidth(t *testing.T) {
	data := mustRender(t, sampleDoc())
	docXML := zipEntry(t, data, "word/document.xml")

	start := strings.Index(docXML, "<w:tblGrid>")
	if start < 0 {
		t.Fatal("未找到 tblGrid")
	}
	end := strings.Index(docXML[start:], "</w:tblGrid>")
	grid := docXML[start : start+end]

	sum := 0
	for _, part := range strings.Split(grid, `w:w="`)[1:] {
		val := part[:strings.Index(part, `"`)]
		sum += atoi(val)
	}
	if sum != 8306 {
		t.Errorf("表格列宽之和 = %d, want 8306", sum)
	}
}

func TestHeaderRowHasFillAndRepeat(t *testing.T) {
	docXML := zipEntry(t, mustRender(t, sampleDoc()), "word/document.xml")
	if !strings.Contains(docXML, `w:fill="F3F4F6"`) {
		t.Error("表头应有底色 F3F4F6")
	}
	if !strings.Contains(docXML, `<w:tblHeader/>`) {
		t.Error("表头应设置跨页重复")
	}
	if !strings.Contains(docXML, `w:fill="FAFAFA"`) {
		t.Error("偶数行应有浅底色 FAFAFA")
	}
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return n
		}
		n = n*10 + int(r-'0')
	}
	return n
}
