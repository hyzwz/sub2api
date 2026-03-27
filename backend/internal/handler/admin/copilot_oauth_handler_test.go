package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type copilotOAuthClientHandlerStub struct {
	deviceCodeResp pkgcopilot.DeviceCodeResponse
	pollResp       pkgcopilot.DevicePollResponse
	userResp       pkgcopilot.GitHubUser
}

func (s *copilotOAuthClientHandlerStub) RequestDeviceCode(_ context.Context, _, _ string) (pkgcopilot.DeviceCodeResponse, error) {
	return s.deviceCodeResp, nil
}

func (s *copilotOAuthClientHandlerStub) PollAccessToken(_ context.Context, _, _ string) (pkgcopilot.DevicePollResponse, error) {
	return s.pollResp, nil
}

func (s *copilotOAuthClientHandlerStub) GetUser(_ context.Context, _ string) (pkgcopilot.GitHubUser, error) {
	return s.userResp, nil
}

func TestCopilotOAuthHandler_CreateDeviceCode(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := service.NewCopilotOAuthService(&copilotOAuthClientHandlerStub{
		deviceCodeResp: pkgcopilot.DeviceCodeResponse{
			DeviceCode:      "device-123",
			UserCode:        "ABCD-EFGH",
			VerificationURI: "https://github.com/login/device",
			ExpiresIn:       900,
			Interval:        5,
		},
	}, "client-123", "read:user")
	handler := NewCopilotOAuthHandler(svc)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/copilot/oauth/device-code", nil)

	handler.CreateDeviceCode(c)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "\"device_code\":\"device-123\"")
}

func TestCopilotOAuthHandler_PollToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := service.NewCopilotOAuthService(&copilotOAuthClientHandlerStub{
		pollResp: pkgcopilot.DevicePollResponse{
			State: pkgcopilot.DevicePollStateAuthorized,
			Token: &pkgcopilot.GitHubAccessTokenResponse{
				AccessToken: "gho_123",
				TokenType:   "bearer",
			},
		},
		userResp: pkgcopilot.GitHubUser{
			ID:    12345,
			Login: "octocat",
		},
	}, "client-123", "read:user")
	handler := NewCopilotOAuthHandler(svc)

	body, err := json.Marshal(map[string]any{"device_code": "device-123"})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/copilot/oauth/poll-token", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	handler.PollToken(c)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "\"status\":\"success\"")
	require.Contains(t, rec.Body.String(), "\"access_token\":\"gho_123\"")
}
