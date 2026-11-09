package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/Tencent/WeKnora/internal/utils"
)

var dataSchemaTool = BaseTool{
	name:        ToolDataSchema,
	description: "Use this tool to get the schema information of a CSV or Excel file loaded into DuckDB. It returns the table name, columns, and row count.",
	schema:      utils.GenerateSchema[DataSchemaInput](),
}

type DataSchemaInput struct {
	KnowledgeID string `json:"knowledge_id" jsonschema:"short dN document ID to query"`
	SheetName   string `json:"sheet_name,omitempty" jsonschema:"For report analyst Excel workbooks: omit to list sheets or specify one sheet to get SQL columns"`
}

type DataSchemaTool struct {
	BaseTool
	knowledgeService interfaces.KnowledgeService
	chunkRepo        interfaces.ChunkRepository
	targetChunkTypes []types.ChunkType
	searchTargets    types.SearchTargets
	scopeEnforced    bool
	reportAnalysis   *DataAnalysisTool
}

func (t *DataSchemaTool) WithReportWorkbook(analysis *DataAnalysisTool) {
	t.reportAnalysis = analysis
}

func (t *DataSchemaTool) Cleanup(ctx context.Context) {
	if t.reportAnalysis != nil {
		t.reportAnalysis.Cleanup(ctx)
	}
}

// WithSearchTargets enables Agent request-scope authorization. An Agent turn
// with no search target must reject every document rather than fall back to
// the unrestricted service-owned lookup.
func (t *DataSchemaTool) WithSearchTargets(searchTargets types.SearchTargets) *DataSchemaTool {
	t.searchTargets = searchTargets
	t.scopeEnforced = true
	return t
}

func NewDataSchemaTool(knowledgeService interfaces.KnowledgeService, chunkRepo interfaces.ChunkRepository, targetChunkTypes ...types.ChunkType) *DataSchemaTool {
	if len(targetChunkTypes) == 0 {
		targetChunkTypes = []types.ChunkType{types.ChunkTypeTableSummary, types.ChunkTypeTableColumn}
	}
	return &DataSchemaTool{
		BaseTool:         dataSchemaTool,
		knowledgeService: knowledgeService,
		chunkRepo:        chunkRepo,
		targetChunkTypes: targetChunkTypes,
	}
}

// Execute executes the tool logic
func (t *DataSchemaTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var input DataSchemaInput
	if err := json.Unmarshal(args, &input); err != nil {
		return &types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to parse input args: %v", err),
		}, err
	}

	// Get knowledge to get TenantID (use IDOnly to support cross-tenant shared KB)
	var knowledge *types.Knowledge
	var err error
	if t.scopeEnforced {
		knowledge, err = authorizeKnowledgeInSearchTargets(ctx, t.searchTargets, input.KnowledgeID, t.knowledgeService)
	} else {
		knowledge, err = t.knowledgeService.GetKnowledgeByIDOnly(ctx, input.KnowledgeID)
	}
	if err != nil || knowledge == nil {
		if err == nil {
			err = fmt.Errorf("knowledge service returned an empty result")
		}
		return &types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to get knowledge '%s': %v", input.KnowledgeID, err),
		}, err
	}

	if t.reportAnalysis != nil && isReportExcel(knowledge) {
		output, err := t.reportAnalysis.describeReportWorkbook(ctx, knowledge, input.SheetName)
		if err != nil {
			return &types.ToolResult{Success: false, Error: err.Error()}, err
		}
		return &types.ToolResult{Success: true, Output: output}, nil
	}

	// Get chunks for the knowledge ID using ChunkRepository
	// We only need table summary and column chunks
	chunkTypes := t.targetChunkTypes
	page := &types.Pagination{
		Page:     1,
		PageSize: 100,
	}
	enabled := true

	var chunks []*types.Chunk
	for {
		batch, total, listErr := t.chunkRepo.ListPagedChunksByKnowledgeID(
			ctx,
			knowledge.TenantID,
			input.KnowledgeID,
			page,
			chunkTypes,
			nil,   // tagIDs
			"",    // keyword
			"",    // searchField
			"asc", // sortOrder
			"",    // knowledgeType
			&enabled,
		)
		if listErr != nil {
			return &types.ToolResult{
				Success: false,
				Error:   fmt.Sprintf("Failed to list chunks for knowledge ID '%s': %v", input.KnowledgeID, listErr),
			}, listErr
		}
		chunks = append(chunks, batch...)
		if len(batch) == 0 || int64(len(chunks)) >= total {
			break
		}
		page.Page++
	}

	summaryContent := tableSchemaContent(chunks, types.ChunkTypeTableSummary)
	columnContent := tableSchemaContent(chunks, types.ChunkTypeTableColumn)

	if summaryContent == "" || columnContent == "" {
		return &types.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("No table schema information found for knowledge ID '%s'", input.KnowledgeID),
		}, fmt.Errorf("no schema info found")
	}

	output := fmt.Sprintf("%s\n\n%s", summaryContent, columnContent)

	return &types.ToolResult{
		Success: true,
		Output:  output,
		Data: map[string]interface{}{
			"summary": summaryContent,
			"columns": columnContent,
		},
	}, nil
}

// tableSchemaContent joins source slices, removing configured overlap while
// keeping legacy metadata chunks (which have no source offsets) readable.
func tableSchemaContent(chunks []*types.Chunk, kind types.ChunkType) string {
	ordered := append([]*types.Chunk(nil), chunks...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].ChunkIndex < ordered[j].ChunkIndex })
	var out strings.Builder
	end := 0
	for _, c := range ordered {
		if c.ChunkType != kind {
			continue
		}
		runes := []rune(c.Content)
		if c.EndAt > c.StartAt && c.EndAt-c.StartAt == len(runes) {
			skip := max(0, end-c.StartAt)
			if skip < len(runes) {
				out.WriteString(string(runes[skip:]))
			}
			end = max(end, c.EndAt)
		} else {
			out.WriteString(c.Content)
		}
	}
	return out.String()
}
