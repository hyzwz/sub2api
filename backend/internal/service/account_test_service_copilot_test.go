//go:build unit

package service

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAccountTestService_CopilotUsesGitHubTokenExchangeAndNormalizedModel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, recorder := newSoraTestContext()

	upstream := &queuedHTTPUpstream{
		responses: []*http.Response{
			newJSONResponse(http.StatusOK, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\ndata: {\"type\":\"response.completed\"}\n\n"),
		},
	}
	provider := NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-short-lived",
			ExpiresAt: 1893456000,
			Endpoints: pkgcopilot.TokenExchangeEndpoints{API: "https://unused.githubcopilot.test"},
		},
	})
	svc := &AccountTestService{
		httpUpstream:         upstream,
		copilotTokenProvider: provider,
	}
	account := &Account{
		ID:          91,
		Platform:    PlatformCopilot,
		Type:        AccountTypeSetupToken,
		Concurrency: 1,
		Credentials: map[string]any{
			"github_token": "ghu_source",
			"base_url":     "https://copilot-proxy.example.com",
		},
	}

	err := svc.testCopilotAccountConnection(ctx, account, "claude-sonnet-4-5-20250929")
	require.NoError(t, err)
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "https://copilot-proxy.example.com/responses", upstream.requests[0].URL.String())
	require.Equal(t, "Bearer copilot-short-lived", upstream.requests[0].Header.Get("Authorization"))

	var payload map[string]any
	require.NoError(t, json.NewDecoder(upstream.requests[0].Body).Decode(&payload))
	require.Equal(t, "claude-sonnet-4.5", payload["model"])

	body := recorder.Body.String()
	require.Contains(t, body, "\"type\":\"content\"")
	require.Contains(t, body, "\"text\":\"hello\"")
	require.Contains(t, body, "\"type\":\"test_complete\",\"success\":true")
}

func TestAccountTestService_TestAccountConnectionRoutesCopilot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := newSoraTestContext()

	account := &Account{
		ID:          92,
		Platform:    PlatformCopilot,
		Type:        AccountTypeSetupToken,
		Concurrency: 1,
		Credentials: map[string]any{"github_token": "ghu_source"},
	}
	repo := &mockAccountRepoForGemini{accountsByID: map[int64]*Account{92: account}}
	upstream := &queuedHTTPUpstream{
		responses: []*http.Response{
			newJSONResponse(http.StatusOK, "data: {\"type\":\"response.completed\"}\n\n"),
		},
	}
	svc := &AccountTestService{
		accountRepo:          repo,
		httpUpstream:         upstream,
		copilotTokenProvider: NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{resp: pkgcopilot.TokenExchangeResponse{Token: "copilot-short-lived", ExpiresAt: 1893456000}}),
	}

	err := svc.TestAccountConnection(ctx, 92, "", "")
	require.NoError(t, err)
	require.Len(t, upstream.requests, 1)
	require.True(t, strings.HasSuffix(upstream.requests[0].URL.String(), "/responses"))
}
