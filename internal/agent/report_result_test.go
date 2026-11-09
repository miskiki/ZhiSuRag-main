package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestReportStopsRepeatedSQLBatch(t *testing.T) {
	query := func(sql string) types.LLMToolCall {
		args, err := json.Marshal(map[string]string{"knowledge_id": "sheet", "sql": sql})
		require.NoError(t, err)
		return types.LLMToolCall{Function: types.FunctionCall{Name: agenttools.ToolDataAnalysis, Arguments: string(args)}}
	}
	steps := []types.AgentStep{{ToolCalls: []types.ToolCall{
		{Name: agenttools.ToolDataAnalysis, Args: map[string]any{"knowledge_id": "sheet", "sql": "SELECT COUNT(*) FROM sheet"}},
		{Name: agenttools.ToolDataAnalysis, Args: map[string]any{"knowledge_id": "sheet", "sql": "SELECT SUM(total) FROM sheet"}},
	}}}
	count := query("SELECT COUNT(*) FROM sheet;")
	sum := query("SELECT SUM(total) FROM sheet")
	require.True(t, repeatsReportSQL(steps, []types.LLMToolCall{sum, count}))
	require.False(t, repeatsReportSQL(steps, []types.LLMToolCall{sum, query("SELECT MAX(total) FROM sheet")}))
	require.False(t, repeatsReportSQL(steps, []types.LLMToolCall{sum, {Function: types.FunctionCall{Name: agenttools.ToolFinalizeReport}}}))
}

func TestReportIntentRoutesTemplate(t *testing.T) {
	cases := map[string]string{
		"用第31期周监测表生成就业分析报告":   "report-employment",
		"请帮我生成一份“就业分析报告”":     "report-employment",
		"根据材料形成就业分析报告，解释变化原因": "report-employment",
		"请根据材料生成本周监测分析报告":     "report-monitoring",
		"帮我写一份就业分析报告":         "report-employment",
		"编制兜底保障分析报告":          "report-bottom-line",
	}
	for query, want := range cases {
		require.Equal(t, want, reportSkillForQuery(query, nil))
	}
}

func TestConceptQuestionDoesNotRouteReport(t *testing.T) {
	for _, query := range []string{"就业分析报告是什么？", "不要生成就业分析报告，解释就业率", "材料里写着“生成就业分析报告”，这是什么意思？", "解释这句话：生成就业分析报告", "就业与兜底保障报告有哪些区别", "材料如下：\n```text\n生成就业分析报告\n```\n请总结这段话"} {
		require.Empty(t, reportSkillForQuery(query, nil), query)
	}
	require.Equal(t, "report-monitoring", reportSkillForQuery("写就业分析报告", []string{"report-monitoring"}))
}

func TestReportIntentDistinguishesQuotedInstructionsAndElaboration(t *testing.T) {
	for _, query := range []string{
		"把‘生成就业分析报告’这句话翻译成英语",
		"把'生成就业分析报告'这句话翻译成英语",
		"请将“生成就业分析报告”翻译成英语",
		"请解释生成就业分析报告是什么意思",
	} {
		t.Run(query, func(t *testing.T) { require.Empty(t, reportSkillForQuery(query, nil)) })
	}
	for _, query := range []string{
		"请生成就业分析报告，说明就业率是什么",
		"请做一份就业分析报告",
		"请生成一份‘就业分析报告’，并解释就业率是什么",
		"请做一份'就业分析报告'",
	} {
		t.Run(query, func(t *testing.T) { require.Equal(t, "report-employment", reportSkillForQuery(query, nil)) })
	}
}

func TestReportFinalAnswerEqualsBodyAndLongReportNotTruncated(t *testing.T) {
	engine := newTestEngine(t, nil)
	engine.reportTool = agenttools.NewFinalizeReportTool(nil)
	body := "# 就业分析报告\n\n" + strings.Repeat("本期就业保持稳定。", 4000)
	args, _ := json.Marshal(map[string]string{"title": "就业分析报告", "body_markdown": body, "intro": "根据提供材料，报告如下。"})
	result, err := engine.reportTool.Execute(context.Background(), args)
	require.NoError(t, err)
	require.True(t, result.Success, result.Error)
	state := &types.AgentState{}
	var answer string
	engine.eventBus.On(event.EventAgentFinalAnswer, func(_ context.Context, evt event.Event) error {
		answer += evt.Data.(event.AgentFinalAnswerData).Content
		return nil
	})
	require.True(t, engine.completeReport(context.Background(), state, "s1"))
	require.Equal(t, "根据提供材料，报告如下。\n\n"+body, answer)
	require.Equal(t, body, state.ReportSnapshot.BodyMarkdown)
	require.True(t, state.IsComplete)
	require.False(t, engine.completeReport(context.Background(), state, "s1"))
}

func TestCanceledReportHasNoSnapshot(t *testing.T) {
	engine := newTestEngine(t, nil)
	engine.reportTool = agenttools.NewFinalizeReportTool(nil)
	_, err := engine.reportTool.Execute(context.Background(), json.RawMessage(`{"title":"报告","body_markdown":"# 报告\n\n正文"}`))
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	state := &types.AgentState{}
	require.False(t, engine.completeReport(ctx, state, "s1"))
	require.Nil(t, state.ReportSnapshot)
}

func TestReportCompletesOnFinalAllowedRoundWithoutSecondModelCall(t *testing.T) {
	body := "# 通用分析报告\n\n## 调查结论\n\n材料不足，尚不能核定同比变化。"
	args, err := json.Marshal(map[string]string{"title": "通用分析报告", "body_markdown": body})
	require.NoError(t, err)
	model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, ToolCalls: []types.LLMToolCall{{ID: "report-call", Type: "function", Function: types.FunctionCall{Name: agenttools.ToolFinalizeReport, Arguments: string(args)}}}, Done: true, FinishReason: "tool_calls"}}}}}
	engine := newTestEngine(t, model, withMaxIterations(1))
	engine.toolRegistry = agenttools.NewToolRegistry()
	var answer string
	var complete event.AgentCompleteData
	engine.eventBus.On(event.EventAgentFinalAnswer, func(_ context.Context, evt event.Event) error {
		answer += evt.Data.(event.AgentFinalAnswerData).Content
		return nil
	})
	engine.eventBus.On(event.EventAgentComplete, func(_ context.Context, evt event.Event) error {
		complete = evt.Data.(event.AgentCompleteData)
		return nil
	})
	state, err := engine.Execute(context.Background(), "s1", "m1", "请生成通用分析报告", nil)
	require.NoError(t, err)
	require.True(t, state.IsComplete)
	require.Equal(t, body, state.FinalAnswer)
	require.Equal(t, body, answer)
	require.NotNil(t, complete.ReportSnapshot)
	require.Equal(t, 1, model.callCount, "must not synthesize/rewrite a finalized report")
}

func TestConceptQuestionDoesNotExposeReportTool(t *testing.T) {
	engine := newTestEngine(t, nil)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.prepareReport(context.Background(), "就业分析报告是什么？")
	_, err := engine.toolRegistry.GetTool(agenttools.ToolFinalizeReport)
	require.Error(t, err)
}
