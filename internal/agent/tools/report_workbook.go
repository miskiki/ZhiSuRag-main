package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/Tencent/WeKnora/internal/report/source/tabular"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

// Shared by data_schema and data_analysis for one turn, after authorization.
type reportWorkbookReader struct {
	mu        sync.Mutex
	prefix    string
	workbooks map[string][]tabular.ReportSheet
	tables    map[string]*TableSchema
}

func (t *DataAnalysisTool) UseReportWorkbook() {
	t.reportWorkbook = &reportWorkbookReader{
		prefix:    "r_" + strings.ReplaceAll(uuid.NewString(), "-", ""),
		workbooks: make(map[string][]tabular.ReportSheet),
		tables:    make(map[string]*TableSchema),
	}
}

func isReportExcel(knowledge *types.Knowledge) bool {
	return strings.EqualFold(knowledge.FileType, "xlsx") || strings.EqualFold(knowledge.FileType, "xls")
}

const reportSQLAlias = "report_sheet"

// Match relation tokens while skipping strings, comments and other quoted identifiers.
var reportSQLRelation = regexp.MustCompile(`(?i)'(?:''|[^'])*'|--[^\r\n]*|/\*[\s\S]*?\*/|\b(?:FROM|JOIN)\s+("(?:""|[^"])*"|[\pL\pN_]+)|"(?:""|[^"])*"`)

func reportSQLReferences(sql string) []string {
	var names []string
	for _, match := range reportSQLRelation.FindAllStringSubmatch(sql, -1) {
		if match[1] != "" {
			names = append(names, strings.ReplaceAll(strings.Trim(match[1], `"`), `""`, `"`))
		}
	}
	return names
}

func (t *DataAnalysisTool) loadQuerySchema(ctx context.Context, input *DataAnalysisInput) (*TableSchema, error) {
	if t.reportWorkbook == nil {
		return t.LoadFromKnowledgeID(ctx, input.KnowledgeID)
	}
	knowledge, err := t.knowledgeService.GetKnowledgeByIDOnly(ctx, input.KnowledgeID)
	if err != nil {
		return nil, err
	}
	if knowledge == nil {
		return nil, fmt.Errorf("knowledge service returned an empty result")
	}
	if !isReportExcel(knowledge) {
		return t.LoadFromKnowledge(ctx, knowledge)
	}
	sheets, _, err := t.reportWorksheet(ctx, knowledge, "", false)
	if err != nil {
		return nil, err
	}
	sheetName := input.SheetName
	if sheetName == "" {
		refs := reportSQLReferences(input.Sql)
		for _, ref := range refs {
			for _, sheet := range sheets {
				if ref != sheet.Name {
					continue
				}
				if sheetName != "" && sheetName != ref {
					return nil, fmt.Errorf("一次查询只能读取一张工作表，请传入准确的 sheet_name")
				}
				sheetName = ref
			}
		}
		if sheetName == "" {
			reader := t.reportWorkbook
			reader.mu.Lock()
			for _, sheet := range sheets {
				if reader.tables[knowledge.ID+"\x00"+sheet.Name] != nil {
					if sheetName != "" {
						sheetName = ""
						break
					}
					sheetName = sheet.Name
				}
			}
			reader.mu.Unlock()
		}
	}
	_, schema, err := t.reportWorksheet(ctx, knowledge, sheetName, true)
	if err != nil {
		return nil, err
	}
	input.Sql = reportSQLRelation.ReplaceAllStringFunc(input.Sql, func(token string) string {
		refs := reportSQLReferences(token)
		if len(refs) == 1 && (refs[0] == sheetName && sheetName != "" || strings.EqualFold(refs[0], reportSQLAlias)) {
			return token[:strings.IndexAny(token, " \t\r\n")] + " " + schema.TableName
		}
		return token
	})
	return schema, nil
}

func (t *DataAnalysisTool) describeReportWorkbook(ctx context.Context, knowledge *types.Knowledge, sheetName string) (string, error) {
	sheets, schema, err := t.reportWorksheet(ctx, knowledge, sheetName, false)
	if err != nil {
		return "", err
	}
	if schema != nil {
		display := *schema
		display.TableName = reportSQLAlias
		output := fmt.Sprintf("工作表 %q\n%s\n调用 data_analysis 时传入 sheet_name=%q，SQL 使用 FROM %s。按地区列实际值筛选合计行。", sheetName, display.Description(), sheetName, reportSQLAlias)
		rows, err := t.executeSingleQuery(ctx, "SELECT * FROM "+schema.TableName+" LIMIT 1")
		if err == nil && len(rows) != 0 {
			preview, err := json.Marshal(rows[0])
			if err == nil && len(preview) <= 4096 {
				output += "\n表中首条数据（先核对地区和口径）：" + string(preview)
			}
		}
		return output, nil
	}
	var output strings.Builder
	output.WriteString("Excel worksheets. Call data_schema with an exact sheet_name to get its normalized SQL table and columns.\n")
	for _, sheet := range sheets {
		fmt.Fprintf(&output, "- %q: %s (%d data rows)\n", sheet.Name, sheet.Title, sheet.RowCount())
	}
	return output.String(), nil
}

func (t *DataAnalysisTool) reportWorksheet(ctx context.Context, knowledge *types.Knowledge, sheetName string, query bool) ([]tabular.ReportSheet, *TableSchema, error) {
	reader := t.reportWorkbook
	reader.mu.Lock()
	defer reader.mu.Unlock()

	sheets := reader.workbooks[knowledge.ID]
	if sheets == nil {
		path, cleanup, err := t.materializeKnowledgeFile(ctx, knowledge)
		if err != nil {
			return nil, nil, err
		}
		defer cleanup()
		sheets, err = tabular.ReadReportWorkbook(ctx, path)
		if err != nil {
			return nil, nil, err
		}
		reader.workbooks[knowledge.ID] = sheets
	}
	if sheetName == "" && !query {
		return sheets, nil, nil
	}
	if sheetName == "" && len(sheets) == 1 {
		sheetName = sheets[0].Name
	}
	for _, sheet := range sheets {
		if sheet.Name != sheetName {
			continue
		}
		if err := t.ensureDB(); err != nil {
			return nil, nil, err
		}
		key := knowledge.ID + "\x00" + sheetName
		if schema := reader.tables[key]; schema != nil {
			return sheets, schema, nil
		}
		tableName := fmt.Sprintf("%s_%d", reader.prefix, len(t.createdTables))
		t.recordCreatedTable(tableName)
		info, err := sheet.CreateTable(ctx, t.db, tableName)
		if err != nil {
			return nil, nil, err
		}
		schema := &TableSchema{TableName: tableName, RowCount: info.Rows}
		for _, col := range info.Columns {
			kind := col.Kind.DDLType()
			if col.Kind == tabular.KindPercent {
				kind += " (fraction; 0.12 = 12%)"
			}
			schema.Columns = append(schema.Columns, ColumnInfo{Name: col.Name, Type: kind, Nullable: "YES"})
		}
		reader.tables[key] = schema
		return sheets, schema, nil
	}
	return nil, nil, fmt.Errorf("工作表 %q 不可用，请先调用 data_schema 列出工作表，再传入准确的 sheet_name", sheetName)
}
