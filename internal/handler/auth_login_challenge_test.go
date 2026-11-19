package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

type challengeLoginService struct {
	interfaces.UserService
	attempts int
}

func (s *challengeLoginService) Login(_ context.Context, req *types.LoginRequest) (*types.LoginResponse, error) {
	s.attempts++
	if req.Password != "valid-password" {
		return &types.LoginResponse{Message: "internal credential detail"}, nil
	}
	return &types.LoginResponse{Success: true, Token: "test-token"}, nil
}

func TestPasswordLoginRequiresSingleUseChallenge(t *testing.T) {
	service := &challengeLoginService{}
	h := &AuthHandler{userService: service}
	router := gin.New()
	router.GET("/challenge", h.IssueLoginChallenge)
	router.POST("/login", h.Login)

	issue := httptest.NewRecorder()
	router.ServeHTTP(issue, httptest.NewRequest(http.MethodGet, "/challenge", nil))
	var challenge struct{ ID, Image string }
	if err := json.Unmarshal(issue.Body.Bytes(), &challenge); err != nil || issue.Code != 200 ||
		issue.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(challenge.Image, "data:image/png;base64,") {
		t.Fatal("challenge endpoint did not return a non-cacheable image")
	}
	// Capture the answer from the server fixture, never from the public response.
	answer := h.loginChallenges.pending[challenge.ID].answer
	if len(answer) != 4 || !strings.ContainsAny(answer, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") ||
		!strings.ContainsAny(answer, "23456789") {
		t.Fatal("expected a four-character code containing letters and digits")
	}
	h.loginChallenges.issue(time.Now().Add(-loginChallengeTTL), "expired", answer)
	login := func(id, code, password string) *httptest.ResponseRecorder {
		body, err := json.Marshal(types.LoginRequest{Email: "employee@example.com", Password: password, ChallengeID: id, ChallengeAnswer: code})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(string(body))))
		return w
	}
	missing := login("", "", "valid-password")
	wrong := login(challenge.ID, "0000", "valid-password")
	replay := login(challenge.ID, answer, "valid-password")
	expired := login("expired", answer, "valid-password")
	for _, w := range []*httptest.ResponseRecorder{missing, wrong, replay, expired} {
		if w.Code != http.StatusUnauthorized || w.Body.String() != missing.Body.String() {
			t.Fatalf("challenge failure leaked a different result: %d %s", w.Code, w.Body.String())
		}
	}
	if service.attempts != 0 {
		t.Fatal("password checked before challenge passed")
	}
	h.loginChallenges.issue(time.Now(), "bad-password", answer)
	invalid := login("bad-password", answer, "wrong-password")
	if invalid.Code != http.StatusUnauthorized || invalid.Body.String() != missing.Body.String() {
		t.Fatal("password failure exposed a different result")
	}
	h.loginChallenges.issue(time.Now(), "valid", answer)
	if w := login("valid", strings.ToLower(answer), "valid-password"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "test-token") {
		t.Fatalf("valid login failed: %d %s", w.Code, w.Body.String())
	}
}
