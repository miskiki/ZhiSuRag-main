package tools

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"

	reportbody "github.com/Tencent/WeKnora/internal/report/body"
	"github.com/Tencent/WeKnora/internal/types"
)

// FinalizedReport is request-local; the full body never travels through the
// generic truncated tool-output or historical tool-message channels.
type FinalizedReport struct {
	Snapshot *types.ReportSnapshot
	Intro    string
	Outro    string
}

type FinalizeReportTool struct {
	BaseTool
	mu               sync.Mutex
	allowedTemplates map[string]bool
	requiredTemplate string
	result           *FinalizedReport
}

func NewFinalizeReportTool(allowedTemplates map[string]bool) *FinalizeReportTool {
	return &FinalizeReportTool{BaseTool: NewBaseTool(ToolFinalizeReport,
		"Complete a formal report requested by the user. Provide the full report Markdown in body_markdown, excluding conversational prefaces/closing offers. This completes the answer immediately; do not generate the report a second time. Omit template_id for generic reports and when a template was already selected for the turn.",
		nil), allowedTemplates: allowedTemplates}
}

func (t *FinalizeReportTool) Parameters() json.RawMessage {
	properties := map[string]any{
		"title": map[string]string{"type": "string"}, "body_markdown": map[string]string{"type": "string"},
		"intro": map[string]string{"type": "string"}, "outro": map[string]string{"type": "string"},
	}
	t.mu.Lock()
	if t.requiredTemplate == "" {
		var available []string
		for id, allowed := range t.allowedTemplates {
			if allowed {
				available = append(available, id)
			}
		}
		if len(available) > 0 {
			slices.Sort(available)
			properties["template_id"] = map[string]any{"type": "string", "enum": available}
		}
	}
	t.mu.Unlock()
	schema, _ := json.Marshal(map[string]any{"type": "object", "properties": properties, "required": []string{"title", "body_markdown"}})
	return schema
}

func (t *FinalizeReportTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var in struct {
		Title    string `json:"title"`
		Body     string `json:"body_markdown"`
		Template string `json:"template_id"`
		Intro    string `json:"intro"`
		Outro    string `json:"outro"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return &types.ToolResult{Success: false, Error: "invalid report arguments"}, nil
	}
	t.mu.Lock()
	requiredTemplate := t.requiredTemplate
	if requiredTemplate != "" && in.Template == "" {
		in.Template = requiredTemplate
	}
	allowed := (in.Template == "" || t.allowedTemplates[in.Template]) && (requiredTemplate == "" || in.Template == requiredTemplate)
	t.mu.Unlock()
	if !allowed {
		message := "本轮未加载该报告模板。通用报告请省略 template_id。需要模板时，请先使用 read_skill 读取本轮有权限使用的报告技能，再提交正文。"
		if requiredTemplate != "" {
			message = "本轮已选定报告模板。请省略 template_id，系统会使用已选模板。"
		}
		return &types.ToolResult{Success: false, Error: message}, nil
	}
	if in.Template != "" && reportbody.ContainsTable(in.Body) {
		return &types.ToolResult{Success: false, Error: "模板报告采用公文段落。请将表格中的已核验数据改写为正文后重新提交。"}, nil
	}
	if requiredTemplate != "" {
		normalized, missing := reportbody.NormalizeTemplateOutline(requiredTemplate, in.Body)
		if missing != "" {
			return &types.ToolResult{Success: false, Error: "模板报告缺少按序排列的章节或该节正文：" + missing + "。请保留完整章节，资料不足的章节应说明具体缺项。"}, nil
		}
		in.Body = normalized
	}
	if in.Template != "" {
		in.Body = reportbody.NumberTemplateHeadings(strings.TrimSpace(in.Title), in.Body)
	}
	snapshot, err := types.NewReportSnapshot(in.Title, in.Body, in.Template)
	if err != nil {
		return &types.ToolResult{Success: false, Error: err.Error()}, nil
	}
	if len([]rune(in.Intro))+len([]rune(in.Outro)) > 4000 {
		return &types.ToolResult{Success: false, Error: "report introduction and closing text exceed limit"}, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.result != nil {
		return &types.ToolResult{Success: false, Error: "report already finalized"}, nil
	}
	t.result = &FinalizedReport{Snapshot: snapshot, Intro: strings.TrimSpace(in.Intro), Outro: strings.TrimSpace(in.Outro)}
	return &types.ToolResult{Success: true, Output: "Report completed.", Data: map[string]interface{}{"display_type": "report_completed", "title": snapshot.Title}}, nil
}

func (t *FinalizeReportTool) Result() *FinalizedReport {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.result
}

func (t *FinalizeReportTool) RequireTemplate(id string) {
	t.AllowTemplate(id)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.requiredTemplate = id
}

func (t *FinalizeReportTool) AllowTemplate(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.allowedTemplates == nil {
		t.allowedTemplates = map[string]bool{}
	}
	t.allowedTemplates[id] = true
}

func (r *FinalizedReport) Answer() string {
	if r == nil || r.Snapshot == nil {
		return ""
	}
	parts := []string{}
	if r.Intro != "" {
		parts = append(parts, r.Intro)
	}
	parts = append(parts, r.Snapshot.BodyMarkdown)
	if r.Outro != "" {
		parts = append(parts, r.Outro)
	}
	return strings.Join(parts, "\n\n")
}

var _ types.Tool = (*FinalizeReportTool)(nil)
