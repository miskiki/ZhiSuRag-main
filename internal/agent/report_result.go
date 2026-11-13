package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/agent/skills"
	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/event"
	reportbody "github.com/Tencent/WeKnora/internal/report/body"
	"github.com/Tencent/WeKnora/internal/types"
)

func reportSQLKey(args map[string]any) string {
	id, _ := args["knowledge_id"].(string)
	sheet, _ := args["sheet_name"].(string)
	sql, _ := args["sql"].(string)
	sql = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	if id == "" || sql == "" {
		return ""
	}
	return id + "\x00" + sheet + "\x00" + sql
}

// A round that only repeats previous SQL cannot add evidence. Mixed rounds
// continue so new queries and report finalization can still run.
func repeatsReportSQL(steps []types.AgentStep, calls []types.LLMToolCall) bool {
	if len(calls) == 0 || len(steps) == 0 {
		return false
	}
	seen := make(map[string]bool)
	lastRound := make(map[string]bool)
	for _, step := range steps {
		for _, call := range step.ToolCalls {
			if call.Name == agenttools.ToolDataAnalysis {
				seen[reportSQLKey(call.Args)] = true
			}
		}
	}
	for _, call := range steps[len(steps)-1].ToolCalls {
		if call.Name == agenttools.ToolDataAnalysis {
			lastRound[reportSQLKey(call.Args)] = true
		}
	}
	for _, call := range calls {
		var args map[string]any
		if call.Function.Name != agenttools.ToolDataAnalysis || json.Unmarshal([]byte(call.Function.Arguments), &args) != nil {
			return false
		}
		key := reportSQLKey(args)
		if key == "" || !seen[key] || (len(calls) == 1 && !lastRound[key]) {
			return false
		}
	}
	return true
}

func isReportRequest(query string) bool {
	return reportbody.IsReportRequest(query)
}

func reportSkillForQuery(query string, pinned []string) string {
	for _, name := range pinned {
		if skills.ReportTemplateID(name) != "" {
			return name
		}
	}
	if !isReportRequest(query) {
		return ""
	}
	// A named report wins over keywords describing its source material.
	named := ""
	for name, phrase := range map[string]string{
		"report-monitoring":  "周监测分析报告",
		"report-employment":  "就业分析报告",
		"report-bottom-line": "兜底保障分析报告",
	} {
		if strings.Contains(query, phrase) {
			if named != "" {
				return ""
			}
			named = name
		}
	}
	if named != "" {
		return named
	}
	matches := []string{}
	for _, entry := range []struct {
		name  string
		terms []string
	}{{"report-monitoring", []string{"周监测", "本周监测", "weekly monitoring"}}, {"report-employment", []string{"就业", "employment"}}, {"report-bottom-line", []string{"兜底", "保障分析", "bottom line", "social assistance"}}} {
		for _, term := range entry.terms {
			if strings.Contains(strings.ToLower(query), term) {
				matches = append(matches, entry.name)
				break
			}
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	if len(matches) == 0 && strings.Contains(query, "监测分析") {
		return "report-monitoring"
	}
	return ""
}

// prepareReport only adds the lightweight completion tool for an actual report
// request. Generic reports remain available independently of template skills.
func (e *AgentEngine) prepareReport(ctx context.Context, query string) {
	pinned := []string{}
	for _, skill := range e.pinnedSkills {
		if skill != nil {
			pinned = append(pinned, skill.Name)
		}
	}
	selected := reportSkillForQuery(query, pinned)
	if !isReportRequest(query) && selected == "" {
		return
	}
	if e.toolRegistry == nil {
		e.toolRegistry = agenttools.NewToolRegistry()
	}
	e.reportTool = agenttools.NewFinalizeReportTool(nil)
	e.toolRegistry.RegisterTool(e.reportTool)
	e.reportPrompt = "\n\nThe user requested a formal report. Compose it once and finish by calling finalize_report with the complete body_markdown. Keep conversational introduction/closing outside body_markdown. Do not invoke report background jobs, automatic knowledge ingestion, or file-generation scripts. Do not invent evidence. If essential requirements are ambiguous, ask a question as normal text instead of finalizing a report."
	if e.config.ReportWorkbook {
		e.reportPrompt += "\nFor Excel, use the dN handle from the current selected documents. Call data_schema with sheet_name if the worksheet is known. Query one sheet with the same sheet_name and FROM report_sheet. Use the real columns and select only the required rows and metrics. The table already represents one worksheet."
	}
	if e.skillsManager == nil || !e.skillsManager.IsEnabled() {
		e.reportPrompt += "\nThis turn uses the generic report format. Omit template_id when calling finalize_report."
		return
	}
	allowed := map[string]bool{}
	for _, meta := range e.skillsManager.GetAllMetadata() {
		if id := skills.ReportTemplateID(meta.Name); id != "" {
			allowed[id] = true
		}
	}
	e.toolRegistry.RegisterTool(agenttools.NewReadReportTemplateTool(func(id string) bool { return allowed[id] }))
	if selected != "" {
		skill, err := e.skillsManager.LoadSkill(ctx, selected)
		if err != nil {
			for _, name := range pinned {
				if name == selected {
					e.reportPrompt += "\nThe requested template skill is unavailable under current permissions. Explain this and ask whether to continue with a generic report; do not pretend to have used the template."
					return
				}
			}
			e.reportPrompt += "\nNo template was selected for this report. Omit template_id unless an authorized report skill is loaded during this turn."
			return
		}
		e.reportTemplateID = skills.ReportTemplateID(selected)
		e.reportTool.RequireTemplate(e.reportTemplateID)
		e.reportPrompt += fmt.Sprintf("\nThe report skill selected for this turn is %s. Follow its instructions:\n%s\nThe server has selected the template for this turn. Omit template_id in finalize_report.", skill.Name, skill.Instructions)
	} else {
		e.reportPrompt += "\nOmit template_id for a generic report. To use a template, first load its authorized report skill with read_skill."
	}
}

func (e *AgentEngine) allowLoadedReportSkill(name string) {
	if e.reportTool != nil {
		if id := skills.ReportTemplateID(name); id != "" {
			e.reportTool.AllowTemplate(id)
		}
	}
}

// The body has its own authoritative snapshot. Do not duplicate it in progress
// cards or persisted tool arguments (and the next-turn model history).
func reportVisibleArguments(tool string, args map[string]any) map[string]any {
	if tool != agenttools.ToolFinalizeReport {
		return args
	}
	out := map[string]any{}
	for _, key := range []string{"title", "template_id"} {
		if value, ok := args[key]; ok {
			out[key] = value
		}
	}
	return out
}

// completeReport is used immediately after tool execution, before the next
// round or max-iterations synthesis can regenerate the document.
func (e *AgentEngine) completeReport(ctx context.Context, state *types.AgentState, sessionID string) bool {
	if ctx.Err() != nil || state.IsComplete || e.reportTool == nil {
		return false
	}
	result := e.reportTool.Result()
	if result == nil {
		return false
	}
	state.FinalAnswer = result.Answer()
	state.ReportSnapshot = result.Snapshot
	state.IsComplete = true
	e.eventBus.Emit(ctx, event.Event{ID: generateEventID("answer"), Type: event.EventAgentFinalAnswer, SessionID: sessionID, Data: event.AgentFinalAnswerData{Content: state.FinalAnswer, Done: true, ReportSnapshot: state.ReportSnapshot}})
	return true
}
