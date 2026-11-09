package service

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/agent/skills"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/report/app"
	reportbody "github.com/Tencent/WeKnora/internal/report/body"
	"github.com/Tencent/WeKnora/internal/types"
)

func (s *sessionService) submitTemplateReport(ctx context.Context, req *types.QARequest, cfg *types.AgentConfig, bus *event.EventBus) (bool, error) {
	if s.reportTasks == nil || !cfg.ReportWorkbook || req.SharedAgentReadOnly ||
		!reportbody.IsReportRequest(req.Query) || !types.TenantRoleFromContext(ctx).HasPermission(types.TenantRoleContributor) {
		return false, nil
	}
	templateID := ""
	for _, name := range req.SkillNames {
		id := skills.ReportTemplateID(name)
		if id == "" {
			continue
		}
		if templateID != "" && templateID != id {
			return true, completeTemplateReport(ctx, bus, req, "请为本次报告选择一项报告技能。", "")
		}
		templateID = id
	}
	if templateID == "" {
		return false, nil
	}
	tenant, ok := types.TenantIDFromContext(ctx)
	owner, userOK := types.UserIDFromContext(ctx)
	if !ok || !userOK || owner == "" {
		return false, nil
	}
	materials := make([]app.Material, 0, len(req.KnowledgeIDs))
	ids := make([]string, 0, len(req.KnowledgeIDs))
	for _, id := range req.KnowledgeIDs {
		if slices.Contains(ids, id) {
			continue
		}
		if !slices.Contains(cfg.KnowledgeIDs, id) {
			return true, completeTemplateReport(ctx, bus, req, "所选材料不在本轮授权范围，请重新选择。", "")
		}
		k, err := s.knowledgeService.GetKnowledgeByID(ctx, id)
		if err != nil || k == nil || k.TenantID != tenant {
			return true, completeTemplateReport(ctx, bus, req, "报告任务需要当前工作空间中有权读取的材料。", "")
		}
		switch strings.ToLower(k.FileType) {
		case "xlsx", "xls", "csv":
		default:
			return true, completeTemplateReport(ctx, bus, req, "模板取数需要 Excel 或 CSV 材料，请选中本期统计表。", "")
		}
		materials = append(materials, app.Material{Name: k.FileName, Size: k.FileSize, Open: func() (io.ReadCloser, error) {
			reader, _, err := s.knowledgeService.GetKnowledgeFile(ctx, id)
			return reader, err
		}})
		ids = append(ids, id)
	}
	if len(materials) == 0 {
		return true, completeTemplateReport(ctx, bus, req, "请先选中本期 Excel 或 CSV 材料，再提交模板报告。", "")
	}
	titles := map[string]string{"monitoring": "周监测分析报告", "employment": "就业分析报告", "bottom_line": "兜底保障分析报告"}
	view, err := s.reportTasks.SubmitChat(ctx, tenant, req.AssistantMessageID, ids, app.Request{
		TemplateID: templateID, Title: titles[templateID], Formats: []string{app.FormatDocx, app.FormatPDF},
	}, materials)
	if err != nil {
		return true, fmt.Errorf("提交模板报告任务失败: %w", err)
	}
	return true, completeTemplateReport(ctx, bus, req, "模板报告已提交。可在本条答复下方查看取数、核验和导出进度。", view.ID)
}

func completeTemplateReport(ctx context.Context, bus *event.EventBus, req *types.QARequest, answer, jobID string) error {
	completion := event.AgentCompleteData{
		SessionID: req.Session.ID, MessageID: req.AssistantMessageID, FinalAnswer: answer,
	}
	if jobID != "" {
		completion.Extra = map[string]interface{}{"report_job_id": jobID}
		completion.AgentSteps = []types.AgentStep{{Timestamp: time.Now(), ToolCalls: []types.ToolCall{{
			ID: types.PipelineToolCallIDPrefix + jobID, Name: "report_task",
			Result: &types.ToolResult{Success: true, Data: map[string]interface{}{"report_job_id": jobID}},
		}}}}
	}
	return bus.Emit(ctx, event.Event{
		ID: "report-task-" + req.AssistantMessageID, Type: event.EventAgentComplete, SessionID: req.Session.ID, Data: completion,
	})
}
