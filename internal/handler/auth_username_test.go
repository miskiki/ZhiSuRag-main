package handler

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

type selfUsernameStub struct {
	interfaces.UserService
	actor    *types.User
	err      error
	calledID string
}

func (s *selfUsernameStub) GetCurrentUser(context.Context) (*types.User, error) {
	if s.actor == nil {
		return nil, errors.New("unauthenticated")
	}
	return s.actor, nil
}
func (s *selfUsernameStub) UpdateMyUsername(_ context.Context, id, name string) (*types.UsernameChange, error) {
	s.calledID = id
	if s.err != nil {
		return nil, s.err
	}
	return &types.UsernameChange{
		User:      &types.User{ID: id, Username: name},
		Workspace: &types.WorkspaceNameChange{ID: 12, Name: "newname的空间"},
	}, nil
}
func TestUpdateMyUsernameUsesAuthenticatedIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &selfUsernameStub{actor: &types.User{ID: "signed-in"}}
	r := gin.New()
	r.Use(changePasswordErrorCapture())
	r.PUT("/auth/me/username", (&AuthHandler{userService: stub}).UpdateMyUsername)
	request := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/auth/me/username", bytes.NewBufferString(`{"username":"newname","user_id":"someone-else"}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}
	if w := request(); w.Code != http.StatusOK || stub.calledID != "signed-in" || !bytes.Contains(w.Body.Bytes(), []byte(`"workspace":{"id":12,"name":"newname的空间"}`)) {
		t.Fatalf("status=%d actor=%q body=%s", w.Code, stub.calledID, w.Body.String())
	}
	stub.err = service.ErrUserUsernameExists
	if w := request(); w.Code != http.StatusConflict {
		t.Fatalf("duplicate status=%d", w.Code)
	}
	stub.actor = nil
	stub.calledID = ""
	if w := request(); w.Code != http.StatusUnauthorized || stub.calledID != "" {
		t.Fatalf("unauthenticated status=%d actor=%q", w.Code, stub.calledID)
	}
}
