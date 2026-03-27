//go:build unit

package service

import (
	"context"
	"testing"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/stretchr/testify/require"
)

type copilotDeviceOAuthClientStub struct {
	deviceCodeResp pkgcopilot.DeviceCodeResponse
	pollResp       pkgcopilot.DevicePollResponse
	userResp       pkgcopilot.GitHubUser
	deviceCodeErr  error
	pollErr        error
	userErr        error
	lastClientID   string
	lastScope      string
	lastDeviceCode string
	lastUserToken  string
}

func (s *copilotDeviceOAuthClientStub) RequestDeviceCode(_ context.Context, clientID, scope string) (pkgcopilot.DeviceCodeResponse, error) {
	s.lastClientID = clientID
	s.lastScope = scope
	return s.deviceCodeResp, s.deviceCodeErr
}

func (s *copilotDeviceOAuthClientStub) PollAccessToken(_ context.Context, clientID, deviceCode string) (pkgcopilot.DevicePollResponse, error) {
	s.lastClientID = clientID
	s.lastDeviceCode = deviceCode
	return s.pollResp, s.pollErr
}

func (s *copilotDeviceOAuthClientStub) GetUser(_ context.Context, accessToken string) (pkgcopilot.GitHubUser, error) {
	s.lastUserToken = accessToken
	return s.userResp, s.userErr
}

func TestCopilotOAuthService_RequestDeviceCode(t *testing.T) {
	t.Parallel()

	client := &copilotDeviceOAuthClientStub{
		deviceCodeResp: pkgcopilot.DeviceCodeResponse{
			DeviceCode:      "device-123",
			UserCode:        "ABCD-EFGH",
			VerificationURI: "https://github.com/login/device",
			ExpiresIn:       900,
			Interval:        5,
		},
	}
	svc := NewCopilotOAuthService(client, "client-123", "read:user")

	resp, err := svc.RequestDeviceCode(context.Background())
	require.NoError(t, err)
	require.Equal(t, "client-123", client.lastClientID)
	require.Equal(t, "read:user", client.lastScope)
	require.Equal(t, "device-123", resp.DeviceCode)
}

func TestCopilotOAuthService_PollAuthorizationPending(t *testing.T) {
	t.Parallel()

	client := &copilotDeviceOAuthClientStub{
		pollResp: pkgcopilot.DevicePollResponse{State: pkgcopilot.DevicePollStateAuthorizationPending},
	}
	svc := NewCopilotOAuthService(client, "client-123", "read:user")

	resp, err := svc.PollDeviceCode(context.Background(), "device-123")
	require.NoError(t, err)
	require.Equal(t, pkgcopilot.DevicePollStateAuthorizationPending, resp.State)
	require.Nil(t, resp.User)
}

func TestCopilotOAuthService_PollAuthorizedFetchesUser(t *testing.T) {
	t.Parallel()

	client := &copilotDeviceOAuthClientStub{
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
	}
	svc := NewCopilotOAuthService(client, "client-123", "read:user")

	resp, err := svc.PollDeviceCode(context.Background(), "device-123")
	require.NoError(t, err)
	require.Equal(t, pkgcopilot.DevicePollStateAuthorized, resp.State)
	require.NotNil(t, resp.Token)
	require.NotNil(t, resp.User)
	require.Equal(t, "gho_123", client.lastUserToken)
	require.Equal(t, "octocat", resp.User.Login)
}
