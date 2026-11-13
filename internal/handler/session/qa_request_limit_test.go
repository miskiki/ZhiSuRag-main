package session

import (
	stderrors "errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestParseQARequestRejectsOversizedEnvelope(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Params = gin.Params{{Key: "session_id", Value: "test-session"}}
	c.Request = httptest.NewRequest(http.MethodPost, "/knowledge-chat/test-session", strings.NewReader("{}"))
	c.Request.ContentLength = MaxQARequestBytes + 1

	_, _, err := (&Handler{}).parseQARequest(c, "QA")
	var appErr *apperrors.AppError
	require.True(t, stderrors.As(err, &appErr))
	require.Equal(t, http.StatusRequestEntityTooLarge, appErr.HTTPCode)
}
