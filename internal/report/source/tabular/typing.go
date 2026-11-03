package tabular

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Kind 是列的数据类型。刻意只保留五类：类型越少，取数时模型生成 SQL 的
// 出错面越小，核验时也越容易判断口径。
type Kind string

const (
	// KindText 是兜底类型，任何无法稳定解析的列都归为此类。
	KindText Kind = "text"
	// KindInteger 表示整数列，对应 DuckDB BIGINT。
	KindInteger Kind = "integer"
	// KindNumber 表示小数或千分位数值，对应 DuckDB DOUBLE。
	KindNumber Kind = "number"
	// KindPercent 表示百分数列，入库时统一转成小数（12% → 0.12）。
	KindPercent Kind = "percent"
	// KindDate 表示日期列，入库时统一转成 YYYY-MM-DD 文本。
	KindDate Kind = "date"
)

// Column 是一列的元信息。
type Column struct {
	Name string
	Kind Kind
}

// DDLType 返回该列在 DuckDB 中的建表类型。
func (k Kind) DDLType() string {
	switch k {
	case KindInteger:
		return "BIGINT"
	case KindNumber, KindPercent:
		return "DOUBLE"
	default:
		return "VARCHAR"
	}
}

// nullMarkers 是业务表格里常见的"空值写法"。它们不参与判型，入库时转为 NULL。
// 不把这类值当有效样本，否则一列数字里出现一个「-」就会被误判成文本。
var nullMarkers = map[string]struct{}{
	"": {}, "-": {}, "—": {}, "——": {}, "/": {}, "无": {}, "N/A": {}, "n/a": {}, "NA": {},
}

// 数值正则统一要求"无前导零"：行政区划代码、编号这类列一旦被转成整数，
// 前导零会丢失，后续按代码关联时会匹配不上。宁可当文本。
var (
	intRe     = regexp.MustCompile(`^-?(0|[1-9]\d*)$`)
	numberRe  = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?$`)
	percentRe = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?%$`)
	dateISORe = regexp.MustCompile(`^(\d{4})[-/](\d{1,2})[-/](\d{1,2})$`)
	dateCNRe  = regexp.MustCompile(`^(\d{4})年(\d{1,2})月(\d{1,2})日$`)
)

// InferColumns 逐列推断类型。headers 与返回结果等长、顺序一致。
//
// 判定策略：一列中所有"非空值"必须同时满足某一类型，才判定为该类型；
// 任何一个值不满足就降级为文本。混合列永不猜成数值——猜错的代价是
// 聚合结果错误，而降级为文本只是少了一个能算的列。
func InferColumns(headers []string, rows [][]string) []Column {
	cols := make([]Column, len(headers))
	for i, h := range headers {
		name := strings.TrimSpace(h)
		if name == "" {
			name = fmt.Sprintf("column_%d", i+1)
		}
		cols[i] = Column{Name: name, Kind: inferKind(sampleColumn(rows, i))}
	}
	return cols
}

// sampleColumn 取第 idx 列的有效样本，跳过空值占位符与缺失的单元格。
func sampleColumn(rows [][]string, idx int) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if idx >= len(row) {
			continue
		}
		v := strings.TrimSpace(row[idx])
		if _, isNull := nullMarkers[v]; isNull {
			continue
		}
		out = append(out, v)
	}
	return out
}

func inferKind(samples []string) Kind {
	if len(samples) == 0 {
		return KindText
	}
	if allMatch(samples, func(s string) bool { return percentRe.MatchString(s) }) {
		return KindPercent
	}
	if allMatch(samples, func(s string) bool { return intRe.MatchString(stripThousands(s)) }) {
		return KindInteger
	}
	if allMatch(samples, func(s string) bool { return numberRe.MatchString(stripThousands(s)) }) {
		return KindNumber
	}
	if allMatch(samples, func(s string) bool { return isDate(s) }) {
		return KindDate
	}
	return KindText
}

func allMatch(samples []string, pred func(string) bool) bool {
	for _, s := range samples {
		if !pred(s) {
			return false
		}
	}
	return true
}

func isDate(s string) bool {
	return dateISORe.MatchString(s) || dateCNRe.MatchString(s)
}

func stripThousands(s string) string {
	return strings.ReplaceAll(s, ",", "")
}

// normalizeValue 把原始字符串转成入库值。
//
// 两条原则：
//  1. 空值占位符一律转 nil，由 SQL NULL 表达，不写空字符串——否则
//     COUNT 与 AVG 的分母都会算错。
//  2. 判型为数值但个别值解析失败时，保留原文而不丢弃。丢数据比多一行
//     无法解析的文本更危险，后者在核验时能被发现，前者是静默失真。
func normalizeValue(raw string, kind Kind) interface{} {
	s := strings.TrimSpace(raw)
	if _, isNull := nullMarkers[s]; isNull {
		return nil
	}

	switch kind {
	case KindInteger:
		if !intRe.MatchString(stripThousands(s)) {
			return raw
		}
		n, err := strconv.ParseInt(stripThousands(s), 10, 64)
		if err != nil {
			return raw
		}
		return n
	case KindNumber:
		if !numberRe.MatchString(stripThousands(s)) {
			return raw
		}
		f, err := strconv.ParseFloat(stripThousands(s), 64)
		if err != nil {
			return raw
		}
		return f
	case KindPercent:
		if !percentRe.MatchString(s) {
			return raw
		}
		f, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return raw
		}
		return f / 100
	case KindDate:
		if d, ok := normalizeDate(s); ok {
			return d
		}
		return raw
	default:
		return raw
	}
}

// normalizeDate 把 ISO 与中文日期统一成 YYYY-MM-DD。无法识别时返回 false。
func normalizeDate(s string) (string, bool) {
	if m := dateISORe.FindStringSubmatch(s); m != nil {
		return fmt.Sprintf("%s-%02s-%02s", m[1], pad2(m[2]), pad2(m[3])), true
	}
	if m := dateCNRe.FindStringSubmatch(s); m != nil {
		return fmt.Sprintf("%s-%02s-%02s", m[1], pad2(m[2]), pad2(m[3])), true
	}
	return "", false
}

func pad2(s string) string {
	if len(s) >= 2 {
		return s
	}
	return "0" + s
}

// normalizeHeader 清理列名：去空白、去控制字符。空列名给出占位。
func normalizeHeader(h string, idx int) string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '\x00', '\n', '\r', '\t':
			return -1
		}
		return r
	}, h)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return fmt.Sprintf("column_%d", idx)
	}
	return cleaned
}

// dedupHeaders 归一化列名并消除重名。
//
// 真实报表里重名列很常见（多个"户数"），DuckDB 不接受重复列名，
// 且模型生成的 SQL 无法区分同名两列，会直接算错。
func dedupHeaders(headers []string) []string {
	out := make([]string, len(headers))
	used := make(map[string]bool, len(headers))
	counts := make(map[string]int, len(headers))

	for i, h := range headers {
		base := normalizeHeader(h, i+1)
		name := base
		for used[name] {
			counts[base]++
			name = fmt.Sprintf("%s_%d", base, counts[base]+1)
		}
		used[name] = true
		out[i] = name
	}
	return out
}
