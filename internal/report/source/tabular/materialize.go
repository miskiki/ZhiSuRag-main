package tabular

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/shakinm/xlsReader/xls"
	"github.com/shakinm/xlsReader/xls/structure"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// Source 描述待物化的原始文件。
//
// 刻意只接收本地路径，不接收对象存储句柄：取文件是调用方的事，本包只负责
// "给定一个本地文件，把它变成可查询的表"。这样表格车道与存储后端解耦，
// 也便于单测直接喂临时文件。
type Source struct {
	// Path 是本地文件绝对路径。
	Path string
	// FileType 是扩展名（不带点，大小写不敏感）。
	FileType string
	// SHA256 是原始文件内容指纹。相同指纹跳过重建。
	SHA256 string
	// DisplayName 用于错误信息，通常是知识条目标题。
	DisplayName string
	// PreserveTotals is used by plans that select an explicit source total row.
	PreserveTotals bool
}

// sheet 是一个已解析成行列表的数据表。
type sheet struct {
	Name    string
	Title   string
	Headers []string
	Rows    [][]string
}

func sourceTotalRegions(s sheet) []string {
	city, county, district := -1, -1, -1
	for i, header := range s.Headers {
		switch header {
		case "市":
			city = i
		case "县":
			county = i
		case "区划", "行政区划":
			district = i
		}
	}
	if (city < 0 || county < 0) && district < 0 {
		return nil
	}
	unique := make(map[string]bool)
	for _, row := range s.Rows {
		if district >= 0 && district < len(row) {
			region := strings.TrimSpace(row[district])
			if strings.HasSuffix(region, "省") || strings.HasSuffix(region, "自治区") {
				unique[region] = true
			}
		}
		if city < 0 || county < 0 || city >= len(row) || county >= len(row) {
			continue
		}
		region := strings.TrimSpace(row[city])
		label := strings.TrimSpace(row[county])
		if (strings.HasSuffix(region, "省") || strings.HasSuffix(region, "自治区")) &&
			(label == region+"（合计）" || label == region+"(合计)") {
			unique[region] = true
		}
	}
	out := make([]string, 0, len(unique))
	for region := range unique {
		out = append(out, region)
	}
	sort.Strings(out)
	return out
}

// loadSheets 按文件类型解析成若干数据表。
func loadSheets(src Source) ([]sheet, error) {
	if src.Path == "" {
		return nil, fmt.Errorf("tabular: 缺少文件路径")
	}
	if src.SHA256 == "" {
		return nil, fmt.Errorf("tabular: 缺少文件指纹，无法判断是否需要重建")
	}
	switch normalizeExt(src.FileType) {
	case "csv":
		return loadCSV(src.Path)
	case "xlsx":
		return readXLSX(context.Background(), src.Path, src.PreserveTotals)
	case "xls":
		return readXLS(context.Background(), src.Path, src.PreserveTotals)
	default:
		return nil, fmt.Errorf("tabular: 不支持的文件类型 %q", src.FileType)
	}
}

// totalRowMarkers 是合计行的标志词。业务报表常在一张表里同时给出
// 省级合计、市级合计与县级明细，三层并存。
var totalRowMarkers = []string{"合计", "总计", "小计"}

// isTotalRow 判断一行是否为合计行。
//
// 只看前几列：行政区列总在左侧，深层数值列里出现"合计"字样的可能性极低，
// 放宽范围容易误伤正常数据。
func isTotalRow(row []string) bool {
	limit := 3
	if len(row) < limit {
		limit = len(row)
	}
	for i := 0; i < limit; i++ {
		t := strings.TrimSpace(row[i])
		if t == "" {
			continue
		}
		for _, m := range totalRowMarkers {
			if strings.Contains(t, m) {
				return true
			}
		}
	}
	return false
}

// dropTotalRows 移除合计行。
//
// 这是取数正确性的前提：SUM 一个同时含省合计、市合计、县明细的表，
// 结果会放大数倍（实测海南周监测材料放大三倍，76 万变 230 万）。
// 合计由明细求和即可得到，不需要预先存在于表中。
//
// 若整张表都是合计行（本身就是汇总表），保留原样——删了就没有数据了。
func dropTotalRows(rows [][]string) [][]string {
	if len(rows) == 0 {
		return rows
	}
	kept := make([][]string, 0, len(rows))
	for _, r := range rows {
		if !isTotalRow(r) {
			kept = append(kept, r)
		}
	}
	if len(kept) == 0 {
		return rows
	}
	return kept
}

// createTable 建表并写入数据，返回表的元信息。
func createTable(ctx context.Context, db *sql.DB, name string, sh sheet) (TableInfo, error) {
	headers := dedupHeaders(sh.Headers)
	if len(headers) == 0 {
		return TableInfo{}, fmt.Errorf("tabular: 表 %s 没有可用的列", name)
	}
	cols := InferColumns(headers, sh.Rows)

	// 先删后建：上一轮若在建表中途失败，表会残留但没有元信息记录，
	// 直接 CREATE 会撞名。IF EXISTS 让重建始终幂等。
	if _, err := db.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", quoteIdent(name))); err != nil {
		return TableInfo{}, fmt.Errorf("tabular: 清理旧表 %s 失败: %w", name, err)
	}
	if _, err := db.ExecContext(ctx, buildCreateSQL(name, cols)); err != nil {
		return TableInfo{}, fmt.Errorf("tabular: 建表 %s 失败: %w", name, err)
	}

	if err := insertRows(ctx, db, name, cols, sh.Rows); err != nil {
		return TableInfo{}, err
	}

	return TableInfo{Table: name, Sheet: sh.Name, Rows: int64(len(sh.Rows)), Columns: cols}, nil
}

func buildCreateSQL(name string, cols []Column) string {
	var b strings.Builder
	b.WriteString("CREATE TABLE ")
	b.WriteString(quoteIdent(name))
	b.WriteString(" (")
	for i, c := range cols {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(quoteIdent(c.Name))
		b.WriteString(" ")
		b.WriteString(c.Kind.DDLType())
	}
	b.WriteString(")")
	return b.String()
}

// insertRows 用预编译语句批量写入。整表一个事务：中途失败即回滚，
// 下次 Ensure 会重新建表，不会留下半张表。
func insertRows(ctx context.Context, db *sql.DB, name string, cols []Column, rows [][]string) error {
	if len(rows) == 0 {
		return nil
	}

	placeholders := make([]string, len(cols))
	quoted := make([]string, len(cols))
	for i, c := range cols {
		placeholders[i] = "?"
		quoted[i] = quoteIdent(c.Name)
	}
	stmtSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		quoteIdent(name), strings.Join(quoted, ", "), strings.Join(placeholders, ", "))

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("tabular: 开启事务失败: %w", err)
	}
	stmt, err := tx.PrepareContext(ctx, stmtSQL)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("tabular: 准备写入语句失败: %w", err)
	}
	defer stmt.Close()

	args := make([]interface{}, len(cols))
	for _, row := range rows {
		for i, c := range cols {
			if i < len(row) {
				args[i] = normalizeValue(row[i], c.Kind)
			} else {
				// 表格尾部缺列在真实报表里很常见，补 NULL 而不是报错。
				args[i] = nil
			}
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("tabular: 写入表 %s 失败: %w", name, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("tabular: 提交写入失败: %w", err)
	}
	return nil
}

// —— CSV ——

// loadCSV 读取 CSV。处理三件真实场景里必然遇到的事：
// UTF-8 BOM、GBK 编码、分号或制表符分隔。
func loadCSV(path string) ([]sheet, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("tabular: 读取 CSV 失败: %w", err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	text, err := decodeText(raw)
	if err != nil {
		return nil, err
	}

	records, err := readDelimited(text, detectDelimiter(text))
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("tabular: CSV 内容为空")
	}

	headers := records[0]
	dataRows := trimEmptyRows(records[1:])
	if len(dataRows) == 0 {
		return nil, fmt.Errorf("tabular: CSV 只有表头，没有数据行")
	}
	return []sheet{{Name: "csv", Headers: headers, Rows: dataRows}}, nil
}

// decodeText 在 UTF-8 非法时尝试 GBK。国产业务系统导出的表格默认 GBK 很常见，
// 直接按 UTF-8 读会得到乱码列名，模型据此生成的 SQL 全部错位。
func decodeText(raw []byte) (string, error) {
	if utf8.Valid(raw) {
		return string(raw), nil
	}
	decoded, _, err := transform.Bytes(simplifiedchinese.GBK.NewDecoder(), raw)
	if err != nil {
		return "", fmt.Errorf("tabular: 文件既非 UTF-8 也非 GBK，无法解码: %w", err)
	}
	return string(decoded), nil
}

// detectDelimiter 按首行的出现次数选分隔符。Excel 在部分区域设置下导出的
// CSV 用分号分隔，按逗号解析会把整行当成一列。
func detectDelimiter(text string) rune {
	firstLine := text
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		firstLine = text[:i]
	}
	candidates := []rune{',', ';', '\t'}
	best, bestCount := ',', strings.Count(firstLine, ",")
	for _, d := range candidates[1:] {
		if c := strings.Count(firstLine, string(d)); c > bestCount {
			best, bestCount = d, c
		}
	}
	return best
}

func readDelimited(text string, delim rune) ([][]string, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = delim
	r.FieldsPerRecord = -1 // 容忍列数不齐，真实报表尾部常有缺列
	r.LazyQuotes = true

	var out [][]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("tabular: 解析 CSV 失败: %w", err)
		}
		out = append(out, rec)
	}
	return out, nil
}

// —— XLSX ——

// loadXLSX 逐工作表解析。刻意保留工作表边界而不是合并成一张表：
// 合并后"按表看"只能靠一个附加列过滤，模型经常忘，算错时极难发现。
func loadXLSX(path string) ([]sheet, error) {
	return readXLSX(context.Background(), path, false)
}

// readXLSX preserves source totals when the caller needs to select an
// authoritative summary row rather than recompute it from the detail rows.
func readXLSX(ctx context.Context, path string, preserveTotals bool) ([]sheet, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("tabular: 打开 Excel 失败（文件可能加密或损坏）: %w", err)
	}
	defer f.Close()

	var out []sheet
	for _, name := range f.GetSheetList() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rows, err := f.GetRows(name)
		if err != nil {
			return nil, fmt.Errorf("tabular: 读取工作表 %s 失败: %w", name, err)
		}
		// 合并单元格只有左上角有值，必须先铺开，否则三层表头里
		// 第二三层全是空，列名会变成 column_4、column_5
		rows = fillMerged(f, name, rows)

		headers, dataRows, ok := splitHeaderAndRows(rows)
		if !ok {
			continue // 空工作表或纯标题表，跳过而不是造一张空表
		}
		title := ""
		if len(rows) > 0 && countDistinct(rows[0]) == 1 {
			for _, value := range rows[0] {
				if strings.TrimSpace(value) != "" {
					title = strings.TrimSpace(value)
					break
				}
			}
		}
		if !preserveTotals {
			dataRows = dropTotalRows(dataRows)
		}
		out = append(out, sheet{Name: name, Title: title, Headers: headers, Rows: dataRows})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tabular: Excel 中没有含数据的工作表")
	}
	return out, nil
}

// ReportSheet exposes the normalized workbook structure without exposing
// underlying rows to the caller. Materialize only the sheets queried.
type ReportSheet struct{ sheet }

func ReadReportWorkbook(ctx context.Context, path string) ([]ReportSheet, error) {
	read := readXLSX
	if strings.EqualFold(filepath.Ext(path), ".xls") {
		read = readXLS
	}
	sheets, err := read(ctx, path, true)
	if err != nil {
		return nil, err
	}
	result := make([]ReportSheet, len(sheets))
	for i, sh := range sheets {
		result[i] = ReportSheet{sh}
	}
	return result, nil
}

func (s ReportSheet) RowCount() int { return len(s.Rows) }

func (s ReportSheet) CreateTable(ctx context.Context, db *sql.DB, name string) (TableInfo, error) {
	return createTable(ctx, db, name, s.sheet)
}

// fillMerged 把合并区域的值铺满整个区域。
//
// 业务报表的表头大量使用合并单元格表达层级关系（「脱贫户」跨两列、
// 「防止返贫致贫对象」跨四列）。不铺开的话，读取到的是一堆空字符串，
// 表头完全丢失。
func fillMerged(f *excelize.File, name string, rows [][]string) [][]string {
	merges, err := f.GetMergeCells(name)
	if err != nil || len(merges) == 0 {
		return rows
	}

	// 先扩容到合并区域的最大行，避免逐行 append 时丢失外层扩容
	maxY := len(rows)
	for _, m := range merges {
		if _, y2, err := excelize.CellNameToCoordinates(m.GetEndAxis()); err == nil && y2 > maxY {
			maxY = y2
		}
	}
	for len(rows) < maxY {
		rows = append(rows, nil)
	}

	for _, m := range merges {
		x1, y1, err1 := excelize.CellNameToCoordinates(m.GetStartAxis())
		x2, y2, err2 := excelize.CellNameToCoordinates(m.GetEndAxis())
		if err1 != nil || err2 != nil {
			continue
		}
		v := m.GetCellValue()
		for y := y1; y <= y2; y++ {
			for x := x1; x <= x2; x++ {
				yi, xi := y-1, x-1
				if yi < 0 || yi >= len(rows) {
					continue
				}
				for len(rows[yi]) <= xi {
					rows[yi] = append(rows[yi], "")
				}
				rows[yi][xi] = v
			}
		}
	}
	return rows
}

// splitHeaderAndRows 识别多层表头与数据行。
//
// 业务报表的结构通常是：标题行 → 若干层表头（含合并单元格）→ 数据行。
// 只取第一行有效内容做表头会把第二、三层表头当成数据，所有数值列错位。
func splitHeaderAndRows(rows [][]string) (headers []string, data [][]string, ok bool) {
	// 跳过标题行。合并单元格铺开之后，一行标题会变成多个相同的值，
	// 按「非空单元格数」判断会把它当成有效表头，所以看的是不同值的个数。
	i := 0
	for ; i < len(rows); i++ {
		if countDistinct(rows[i]) >= 2 {
			break
		}
	}
	if i >= len(rows) {
		return nil, nil, false
	}

	// 从 i 起找第一个数据行，之前的都算表头
	dataStart := i
	for ; dataStart < len(rows); dataStart++ {
		if isDataRow(rows[dataStart]) {
			break
		}
	}

	if dataStart >= len(rows) {
		// 全表没有识别出数值行（如纯名录表），退化为首行表头
		data = trimEmptyRows(rows[i+1:])
		if len(data) == 0 {
			return nil, nil, false
		}
		return rows[i], data, true
	}

	headers = mergeHeaders(rows[i:dataStart])
	data = trimEmptyRows(rows[dataStart:])
	if len(data) == 0 || len(headers) == 0 {
		return nil, nil, false
	}
	return headers, data, true
}

// mergeHeaders 把多层表头按列拼接成完整列名。
//
// 上层是分组（「脱贫户」），下层是度量（「户数」），拼成「脱贫户户数」。
// 若下层表述已包含上层（「防止返贫致贫对象」+「防止返贫致贫对象合计」），
// 取更长的那一个，避免出现「防止返贫致贫对象防止返贫致贫对象合计」。
func mergeHeaders(rows [][]string) []string {
	if len(rows) == 0 {
		return nil
	}
	width := 0
	for _, r := range rows {
		if len(r) > width {
			width = len(r)
		}
	}

	out := make([]string, width)
	for x := 0; x < width; x++ {
		var parts []string
		for _, r := range rows {
			if x >= len(r) {
				continue
			}
			v := strings.TrimSpace(r[x])
			if v == "" {
				continue
			}
			if n := len(parts); n > 0 {
				last := parts[n-1]
				switch {
				case last == v:
					continue
				case strings.Contains(v, last):
					parts[n-1] = v
					continue
				case strings.Contains(last, v):
					continue
				}
			}
			parts = append(parts, v)
		}
		out[x] = strings.Join(parts, "")
	}
	return out
}

// isDataRow 判断一行是否为数据行。
//
// 判据是数值单元格占比而非"看起来像数字就停"：业务表的前几列常是
// 市、县、乡等多列文本，只按首个单元格判断会在表头处误停。
func isDataRow(row []string) bool {
	nonEmpty, numeric := 0, 0
	for _, c := range row {
		t := strings.TrimSpace(c)
		if t == "" {
			continue
		}
		nonEmpty++
		if looksNumeric(t) {
			numeric++
		}
	}
	if nonEmpty == 0 {
		return false
	}
	// 四分之一以上是数值即视为数据行。业务表常有多列文本（市/县/乡/村），
	// 阈值定得太高会把真实数据行误判成表头。
	return numeric*4 >= nonEmpty
}

// looksNumeric 判断字符串是否是数值（容忍千分位与百分号）。
func looksNumeric(s string) bool {
	t := strings.ReplaceAll(s, ",", "")
	t = strings.TrimSuffix(t, "%")
	if t == "" {
		return false
	}
	_, err := strconv.ParseFloat(t, 64)
	return err == nil
}

// countDistinct 统计一行里不同非空值的个数。
func countDistinct(row []string) int {
	seen := make(map[string]bool, len(row))
	for _, c := range row {
		if t := strings.TrimSpace(c); t != "" {
			seen[t] = true
		}
	}
	return len(seen)
}

func countNonEmpty(row []string) int {
	n := 0
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			n++
		}
	}
	return n
}

// trimEmptyRows 去掉全空行。表尾常有一堆空行，计入行数会让报告里的统计口径失真。
func trimEmptyRows(rows [][]string) [][]string {
	out := make([][]string, 0, len(rows))
	for _, r := range rows {
		if countNonEmpty(r) == 0 {
			continue
		}
		out = append(out, r)
	}
	return out
}

func normalizeExt(ext string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
}

// loadXLS 解析 Excel 97-2003 旧格式。
//
// 政务材料里 .xls 仍大量存在（本次真实材料中就有一份兜底保障专题数据），
// 不支持会导致整个文件被跳过，报告里凭空少一整块内容。
// excelize 只支持 xlsx，这里用纯 Go 的 xlsReader。
func loadXLS(path string) ([]sheet, error) {
	return readXLS(context.Background(), path, false)
}

func readXLS(ctx context.Context, path string, preserveTotals bool) ([]sheet, error) {
	wb, err := xls.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("tabular: 打开 .xls 失败（可能加密或损坏）: %w", err)
	}
	var cached []map[[2]int]string
	if preserveTotals {
		cached, err = xlsCachedNumbers(path, wb.GetNumberSheets())
		if err != nil {
			return nil, fmt.Errorf("tabular: 读取 .xls 缓存公式值失败: %w", err)
		}
	}

	var out []sheet
	for i := 0; i < wb.GetNumberSheets(); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sh, err := wb.GetSheet(i)
		if err != nil || sh == nil {
			continue
		}
		rows := make([][]string, 0, sh.GetNumberRows())
		for _, r := range sh.GetRows() {
			cols := r.GetCols()
			cells := make([]string, len(cols))
			for k, c := range cols {
				cells[k] = xlsCellText(c)
			}
			rows = append(rows, cells)
		}
		if cached != nil {
			for pos, value := range cached[i] {
				for len(rows) <= pos[0] {
					rows = append(rows, nil)
				}
				for len(rows[pos[0]]) <= pos[1] {
					rows[pos[0]] = append(rows[pos[0]], "")
				}
				rows[pos[0]][pos[1]] = value
			}
			for row, cells := range rows {
				if len(cells) >= 3 && (cells[0] == "区划" || cells[0] == "行政区划" || cells[1] == "区划") {
					rows = rows[row:]
					break
				}
			}
		}
		headers, dataRows, ok := splitHeaderAndRows(rows)
		if !ok {
			continue
		}
		if !preserveTotals {
			dataRows = dropTotalRows(dataRows)
		}
		out = append(out, sheet{Name: sh.GetName(), Headers: headers, Rows: dataRows})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tabular: .xls 中没有含数据的工作表")
	}
	return out, nil
}

// xlsCellText 把单元格转成字符串。
//
// 先取字符串：文本单元格（地名、指标名）只有这一条路。数值单元格的
// GetString 在不同实现下可能返回空，此时退回数值并按整数/小数分别格式化，
// 避免 765446 变成 765446.0。
func xlsCellText(c structure.CellData) string {
	if c == nil {
		return ""
	}
	if s := strings.TrimSpace(c.GetString()); s != "" {
		return s
	}
	v := c.GetFloat64()
	if v == 0 {
		return ""
	}
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
