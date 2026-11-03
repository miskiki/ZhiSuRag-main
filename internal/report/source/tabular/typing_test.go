package tabular

import (
	"math"
	"reflect"
	"testing"
)

func TestInferColumns(t *testing.T) {
	cases := []struct {
		name    string
		headers []string
		rows    [][]string
		want    []Kind
	}{
		{
			name:    "纯整数列",
			headers: []string{"户数"},
			rows:    [][]string{{"123"}, {"456"}, {"0"}},
			want:    []Kind{KindInteger},
		},
		{
			name:    "带负号的整数",
			headers: []string{"净增"},
			rows:    [][]string{{"-12"}, {"30"}},
			want:    []Kind{KindInteger},
		},
		{
			name:    "小数判定为数值",
			headers: []string{"人均纯收入"},
			rows:    [][]string{{"1234.56"}, {"8900"}},
			want:    []Kind{KindNumber},
		},
		{
			name:    "千分位判定为数值",
			headers: []string{"销售额"},
			rows:    [][]string{{"1,234.56"}, {"12,000"}},
			want:    []Kind{KindNumber},
		},
		{
			name:    "百分号判定为百分比",
			headers: []string{"消除率"},
			rows:    [][]string{{"12%"}, {"88.6%"}},
			want:    []Kind{KindPercent},
		},
		{
			name:    "ISO 日期",
			headers: []string{"统计期"},
			rows:    [][]string{{"2026-08-26"}, {"2026-09-01"}},
			want:    []Kind{KindDate},
		},
		{
			name:    "中文日期",
			headers: []string{"统计期"},
			rows:    [][]string{{"2026年8月26日"}},
			want:    []Kind{KindDate},
		},
		{
			name:    "文本列",
			headers: []string{"市县"},
			rows:    [][]string{{"海口市"}, {"三亚市"}},
			want:    []Kind{KindText},
		},
		{
			name:    "数字与文本混合降级为文本",
			headers: []string{"备注"},
			rows:    [][]string{{"123"}, {"待核实"}},
			want:    []Kind{KindText},
		},
		{
			name:    "空值占位符不影响判型",
			headers: []string{"户数"},
			rows:    [][]string{{"123"}, {""}, {"-"}, {"—"}, {"/"}, {"无"}, {"N/A"}},
			want:    []Kind{KindInteger},
		},
		{
			name:    "全为空值判定为文本",
			headers: []string{"空列"},
			rows:    [][]string{{""}, {"-"}},
			want:    []Kind{KindText},
		},
		{
			name:    "无数据行判定为文本",
			headers: []string{"列A", "列B"},
			rows:    nil,
			want:    []Kind{KindText, KindText},
		},
		{
			name:    "多列各自独立判型",
			headers: []string{"市县", "户数", "占比"},
			rows:    [][]string{{"海口市", "123", "12%"}, {"三亚市", "45", "3.2%"}},
			want:    []Kind{KindText, KindInteger, KindPercent},
		},
		{
			name:    "前导零当作文本，避免丢失编码语义",
			headers: []string{"行政区划代码"},
			rows:    [][]string{{"0101"}, {"0234"}},
			want:    []Kind{KindText},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cols := InferColumns(tc.headers, tc.rows)
			got := make([]Kind, len(cols))
			for i, c := range cols {
				got[i] = c.Kind
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("InferColumns kinds = %v, want %v", got, tc.want)
			}
			for i, c := range cols {
				if c.Name != tc.headers[i] {
					t.Errorf("第 %d 列名 = %q, want %q", i, c.Name, tc.headers[i])
				}
			}
		})
	}
}

func TestInferColumnsHandlesRaggedRows(t *testing.T) {
	// 真实表格常有尾部缺列的行，不能因此 panic 或错判。
	headers := []string{"市县", "户数"}
	rows := [][]string{{"海口市", "123"}, {"三亚市"}, {"儋州市", "45", "多余列"}}
	cols := InferColumns(headers, rows)

	if len(cols) != 2 {
		t.Fatalf("列数 = %d, want 2", len(cols))
	}
	if cols[1].Kind != KindInteger {
		t.Errorf("户数列 kind = %q, want %q", cols[1].Kind, KindInteger)
	}
}

func TestNormalizeValue(t *testing.T) {
	cases := []struct {
		raw  string
		kind Kind
		want interface{}
	}{
		{"123", KindInteger, int64(123)},
		{"-12", KindInteger, int64(-12)},
		{"1,234", KindInteger, int64(1234)},
		{"1234.56", KindNumber, 1234.56},
		{"1,234.56", KindNumber, 1234.56},
		{"12%", KindPercent, 0.12},
		{"88.6%", KindPercent, 0.886},
		{"2026-08-26", KindDate, "2026-08-26"},
		{"2026年8月26日", KindDate, "2026-08-26"},
		// 空值占位符统一为 nil，交由 SQL NULL 表达
		{"", KindInteger, nil},
		{"-", KindNumber, nil},
		{"N/A", KindText, nil},
		{"海口市", KindText, "海口市"},
		// 判型为数值但个别值无法解析时保留原文，不静默丢数
		{"待核实", KindInteger, "待核实"},
	}

	for _, tc := range cases {
		got := normalizeValue(tc.raw, tc.kind)
		if !numEqual(got, tc.want) {
			t.Errorf("normalizeValue(%q, %q) = %#v, want %#v", tc.raw, tc.kind, got, tc.want)
		}
	}
}

// numEqual 比较两个值，浮点数用 1e-12 容差。
//
// 百分数转换必然产生二进制浮点误差（88.6/100 = 0.8859999999999999），
// 用精确相等断言会误报。容差取到 1e-12，仍然足以发现任何真实的转换错误。
func numEqual(got, want interface{}) bool {
	if g, ok := got.(float64); ok {
		w, ok2 := want.(float64)
		return ok2 && math.Abs(g-w) <= 1e-12
	}
	return reflect.DeepEqual(got, want)
}

func TestNormalizeHeader(t *testing.T) {
	cases := map[string]string{
		"户数":      "户数",
		" 户数 ":    "户数",
		"销售额（万元）": "销售额（万元）",
		"":        "column_1",
		"  ":      "column_1",
		"a\x00b":  "ab",
		"名称\n备注":  "名称备注",
	}
	for in, want := range cases {
		if got := normalizeHeader(in, 1); got != want {
			t.Errorf("normalizeHeader(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDedupHeaders(t *testing.T) {
	got := dedupHeaders([]string{"户数", "户数", "", "户数"})
	want := []string{"户数", "户数_2", "column_3", "户数_3"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dedupHeaders = %v, want %v", got, want)
	}
}
