package tabular

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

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
}

// sheet 是一个已解析成行列表的数据表。
type sheet struct {
	Name    string
	Headers []string
	Rows    [][]string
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
		return loadXLSX(src.Path)
	case "xls":
		return nil, fmt.Errorf("tabular: 暂不支持 .xls 旧格式，请另存为 .xlsx 后重新导入")
	default:
		return nil, fmt.Errorf("tabular: 不支持的文件类型 %q", src.FileType)
	}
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
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("tabular: 打开 Excel 失败（文件可能加密或损坏）: %w", err)
	}
	defer f.Close()

	var out []sheet
	for _, name := range f.GetSheetList() {
		rows, err := f.GetRows(name)
		if err != nil {
			return nil, fmt.Errorf("tabular: 读取工作表 %s 失败: %w", name, err)
		}
		headers, dataRows, ok := splitHeaderAndRows(rows)
		if !ok {
			continue // 空工作表或纯标题表，跳过而不是造一张空表
		}
		out = append(out, sheet{Name: name, Headers: headers, Rows: dataRows})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tabular: Excel 中没有含数据的工作表")
	}
	return out, nil
}

// splitHeaderAndRows 从工作表内容中识别表头行。
//
// 业务报表的表头上方通常有一行合并单元格的大标题（如"2026年第31期数据材料"），
// 按首行取表头会把标题当成列名。这里跳过开头"有效单元格不足两列"的行。
func splitHeaderAndRows(rows [][]string) (headers []string, data [][]string, ok bool) {
	i := 0
	for ; i < len(rows); i++ {
		if countNonEmpty(rows[i]) >= 2 {
			break
		}
	}
	if i >= len(rows) {
		return nil, nil, false
	}

	headers = rows[i]
	data = trimEmptyRows(rows[i+1:])
	if len(data) == 0 {
		return nil, nil, false
	}
	return headers, data, true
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
