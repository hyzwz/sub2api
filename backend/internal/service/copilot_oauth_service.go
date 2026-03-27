package service

import (
	"context"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
)

const (
	DefaultCopilotOAuthClientID = "Iv1.b507a08c87ecfe98"
	DefaultCopilotOAuthScope    = "read:user"
)

type copilotDeviceOAuthClient interface {
	RequestDeviceCode(ctx context.Context, clientID, scope string) (pkgcopilot.DeviceCodeResponse, error)
	PollAccessToken(ctx context.Context, clientID, deviceCode string) (pkgcopilot.DevicePollResponse, error)
	GetUser(ctx context.Context, accessToken string) (pkgcopilot.GitHubUser, error)
}

type CopilotOAuthPollResult struct {
	State pkgcopilot.DevicePollState            `json:"state"`
	Token *pkgcopilot.GitHubAccessTokenResponse `json:"token,omitempty"`
	User  *pkgcopilot.GitHubUser                `json:"user,omitempty"`
}

type CopilotOAuthService struct {
	client   copilotDeviceOAuthClient
	clientID string
	scope    string
}

func NewCopilotOAuthService(client copilotDeviceOAuthClient, clientID, scope string) *CopilotOAuthService {
	if client == nil {
		client = pkgcopilot.NewDeviceOAuthClient(nil, pkgcopilot.DefaultDeviceOAuthEndpoints())
	}
	if clientID == "" {
		clientID = DefaultCopilotOAuthClientID
	}
	if scope == "" {
		scope = DefaultCopilotOAuthScope
	}
	return &CopilotOAuthService{
		client:   client,
		clientID: clientID,
		scope:    scope,
	}
}

func (s *CopilotOAuthService) RequestDeviceCode(ctx context.Context) (pkgcopilot.DeviceCodeResponse, error) {
	return s.client.RequestDeviceCode(ctx, s.clientID, s.scope)
}

func (s *CopilotOAuthService) PollDeviceCode(ctx context.Context, deviceCode string) (*CopilotOAuthPollResult, error) {
	resp, err := s.client.PollAccessToken(ctx, s.clientID, deviceCode)
	if err != nil {
		return nil, err
	}

	result := &CopilotOAuthPollResult{
		State: resp.State,
		Token: resp.Token,
	}
	if resp.State != pkgcopilot.DevicePollStateAuthorized || resp.Token == nil {
		return result, nil
	}

	user, err := s.client.GetUser(ctx, resp.Token.AccessToken)
	if err != nil {
		return nil, err
	}
	result.User = &user
	return result, nil
}
