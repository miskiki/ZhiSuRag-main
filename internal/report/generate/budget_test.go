package generate

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/llm"
	"github.com/stretchr/testify/require"
)

type truncatedWriter struct{ calls int }

func (w *truncatedWriter) Complete(context.Context, string, string) (string, error) {
	w.calls++
	return "这段不应出现在结果中", llm.ErrOutputLimit
}

func TestSectionBudgetFallbackKeepsVerifiedValues(t *testing.T) {
	writer := &truncatedWriter{}
	g := Generator{llm: writer}
	blocks, err := g.writeSection(context.Background(), sectionInput{
		Title: "收入情况", Available: []string{"6000元及以下户数：0 户", "其他档户数：939 户"},
	}, 0)
	require.NoError(t, err)
	require.Equal(t, 3, writer.calls)
	require.Len(t, blocks, 4)
	require.Equal(t, doc.ToneWarning, blocks[0].Tone)
	require.Equal(t, "0 户", blocks[1].Spans[0].Text)
	require.Equal(t, doc.ToneWarning, blocks[2].Tone)
	require.Equal(t, "939 户", blocks[3].Spans[0].Text)
}
