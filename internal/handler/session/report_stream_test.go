package session

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type reportStreamCollector struct {
	interfaces.StreamManager
	events []interfaces.StreamEvent
}

func (s *reportStreamCollector) AppendEvent(_ context.Context, _, _ string, ev interfaces.StreamEvent) error {
	s.events = append(s.events, ev)
	return nil
}
func TestReportStreamPersistsSnapshotAndIgnoresDuplicateComplete(t *testing.T) {
	collector := &reportStreamCollector{}
	h := NewAgentStreamHandler(context.Background(), "s", "m", "r", 7, types.Message{}.CreatedAt, &types.Message{ID: "m"}, collector, nil, nil)
	snapshot, err := types.NewReportSnapshot("就业报告", "# 就业报告\n\n正文", "")
	require.NoError(t, err)
	ev := event.Event{Data: event.AgentCompleteData{MessageID: "m", FinalAnswer: "引导语\n\n" + snapshot.BodyMarkdown, ReportSnapshot: snapshot}}
	require.NoError(t, h.handleComplete(context.Background(), ev))
	require.Equal(t, snapshot.BodyMarkdown, h.assistantMessage.ReportSnapshot.BodyMarkdown)
	require.Equal(t, snapshot, collector.events[len(collector.events)-1].Data["report_snapshot"])
	count := len(collector.events)
	require.NoError(t, h.handleComplete(context.Background(), ev))
	require.Len(t, collector.events, count)
	require.Equal(t, "引导语\n\n"+snapshot.BodyMarkdown, h.assistantMessage.Content)
}
func TestReportStreamSynthesizedAnswerGetsBodySnapshot(t *testing.T) {
	collector := &reportStreamCollector{}
	h := NewAgentStreamHandler(context.Background(), "s", "m", "r", 7, types.Message{}.CreatedAt, &types.Message{ID: "m"}, collector, nil, nil)
	h.userQuery = "根据材料生成就业分析报告"
	ev := event.Event{Data: event.AgentCompleteData{MessageID: "m", FinalAnswer: "基于资料，生成如下报告。\n\n# 就业分析报告\n\n## 总体情况\n\n正文。\n\n如需进一步调整，我可以继续协助。"}}
	require.NoError(t, h.handleComplete(context.Background(), ev))
	require.NotNil(t, h.assistantMessage.ReportSnapshot)
	require.NotContains(t, h.assistantMessage.ReportSnapshot.BodyMarkdown, "生成如下")
	require.NotContains(t, h.assistantMessage.ReportSnapshot.BodyMarkdown, "我可以")
}
func TestCanceledReportStreamDoesNotAttachSnapshot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h := NewAgentStreamHandler(ctx, "s", "m", "r", 7, types.Message{}.CreatedAt, &types.Message{ID: "m"}, &reportStreamCollector{}, nil, nil)
	snapshot, err := types.NewReportSnapshot("报告", "# 报告\n\n正文", "")
	require.NoError(t, err)
	require.NoError(t, h.handleComplete(context.Background(), event.Event{Data: event.AgentCompleteData{MessageID: "m", FinalAnswer: snapshot.BodyMarkdown, ReportSnapshot: snapshot}}))
	require.Nil(t, h.assistantMessage.ReportSnapshot)
	require.True(t, h.assistantMessage.ReportChecked)
}

func TestQuickAnswerCompletionPublishesReportSnapshot(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		query string
		want  bool
	}{
		{"根据选中的知识库文件做一份成效报告", true},
		{"成效报告是什么？", false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			collector := &reportStreamCollector{}
			msg := &types.Message{ID: "m", IsCompleted: true, Content: "**项目成效报告**\n\n## 总体成效\n\n覆盖三个项目。"}
			h := NewAgentStreamHandler(ctx, "s", "m", "r", 7, msg.CreatedAt, msg, collector, nil, nil)
			attachReportSnapshot(ctx, msg, tc.query, msg.Content, nil)
			require.NoError(t, h.handleComplete(ctx, event.Event{Data: event.AgentCompleteData{FinalAnswer: msg.Content}}))
			complete := collector.events[len(collector.events)-1]
			require.Equal(t, types.ResponseTypeComplete, complete.Type)
			require.Equal(t, tc.want, msg.ReportSnapshot != nil)
			if tc.want {
				require.Equal(t, msg.ReportSnapshot, complete.Data["report_snapshot"])
			} else {
				require.NotContains(t, complete.Data, "report_snapshot")
			}
		})
	}
}
