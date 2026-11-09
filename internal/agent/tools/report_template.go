package tools

import (
	"context"
	"encoding/json"

	reporttemplates "github.com/Tencent/WeKnora/config/report_templates"
	"github.com/Tencent/WeKnora/internal/types"
)

type ReadReportTemplateTool struct {
	BaseTool
	allowed func(string) bool
}

func NewReadReportTemplateTool(allowed func(string) bool) *ReadReportTemplateTool {
	return &ReadReportTemplateTool{BaseTool: NewBaseTool(ToolReadReportTemplate, "Read the canonical YAML structure, indicators and writing guidelines for an authorized report skill. Does not access user material or run scripts.", json.RawMessage(`{"type":"object","properties":{"template_id":{"type":"string","enum":["monitoring","employment","bottom_line"]}},"required":["template_id"]}`)), allowed: allowed}
}
func (t *ReadReportTemplateTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var in struct {
		TemplateID string `json:"template_id"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return &types.ToolResult{Success: false, Error: "invalid template argument"}, nil
	}
	if t.allowed == nil || !t.allowed(in.TemplateID) {
		return &types.ToolResult{Success: false, Error: "template skill is not authorized"}, nil
	}
	content, err := reporttemplates.Read(in.TemplateID)
	if err != nil {
		return &types.ToolResult{Success: false, Error: err.Error()}, nil
	}
	return &types.ToolResult{Success: true, Output: content}, nil
}
func (t *ReadReportTemplateTool) OutputLimitChars(json.RawMessage) int { return 100000 }
