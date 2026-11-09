package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompleteRejectsOversizedInputBeforeCallingProvider(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls++
	}))
	defer server.Close()

	_, err := NewWith(Options{BaseURL: server.URL}).Complete(context.Background(), "报告", strings.Repeat("数据", 5000))
	require.ErrorIs(t, err, ErrContextBudget)
	require.Zero(t, calls)
}

func TestCompleteDoesNotReturnTruncatedProse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"部分正文"},"finish_reason":"length"}]}`))
	}))
	defer server.Close()

	body, err := NewWith(Options{BaseURL: server.URL}).Complete(context.Background(), "报告", "一章")
	require.ErrorIs(t, err, ErrOutputLimit)
	require.Empty(t, body)
}
