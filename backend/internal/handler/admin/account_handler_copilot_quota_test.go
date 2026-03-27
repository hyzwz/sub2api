package admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type adminCopilotQuotaHTTPUpstreamStub struct {
	requests []*http.Request
	resp     *http.Response
	err      error
}

type adminCopilotQuotaExchangeStub struct {
	resp pkgcopilot.TokenExchangeResponse
}

func (s *adminCopilotQuotaExchangeStub) ExchangeToken(_ context.Context, _ string) (pkgcopilot.TokenExchangeResponse, error) {
	return s.resp, nil
}

func (s *adminCopilotQuotaHTTPUpstreamStub) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	s.requests = append(s.requests, req)
	if s.err != nil {
		return nil, s.err
	}
	if s.resp != nil {
		return s.resp, nil
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Body: io.NopCloser(strings.NewReader(`{
			"quota_reset_date":"2026-03-31T00:00:00Z",
			"quota_snapshots":{
				"chat":{"used":5,"remaining":95,"total":100},
				"completions":{"used":2,"remaining":18,"total":20},
				"premium_interactions":{"used":1,"remaining":9,"total":10}
			}
		}`)),
		Header: make(http.Header),
	}, nil
}

func (s *adminCopilotQuotaHTTPUpstreamStub) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, _ bool) (*http.Response, error) {
	return s.Do(req, proxyURL, accountID, accountConcurrency)
}

func TestAccountHandlerGetCopilotQuota(t *testing.T) {
	gin.SetMode(gin.TestMode)

	adminSvc := newStubAdminService()
	adminSvc.accounts = []service.Account{
		{
			ID:          51,
			Name:        "copilot-quota",
			Platform:    service.PlatformCopilot,
			Type:        service.AccountTypeSetupToken,
			Concurrency: 1,
			Status:      service.StatusActive,
			Credentials: map[string]any{
				"github_token": "ghu_source",
				"base_url":     "https://copilot-proxy.example.com",
			},
		},
	}
	upstream := &adminCopilotQuotaHTTPUpstreamStub{}
	copilotGatewayService := service.NewCopilotGatewayService(
		service.NewCopilotTokenProvider(nil, nil, &adminCopilotQuotaExchangeStub{
			resp: pkgcopilot.TokenExchangeResponse{
				Token:     "copilot-short-lived",
				ExpiresAt: time.Now().Add(time.Hour).Unix(),
			},
		}),
		upstream,
	)
	handler := NewAccountHandler(adminSvc, nil, nil, nil, nil, nil, nil, nil, copilotGatewayService, nil, nil, nil, nil, nil)

	router := gin.New()
	router.GET("/api/v1/admin/accounts/:id/copilot-quota", handler.GetCopilotQuota)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts/51/copilot-quota", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "https://copilot-proxy.example.com/quota", upstream.requests[0].URL.String())
	require.Equal(t, "Bearer copilot-short-lived", upstream.requests[0].Header.Get("Authorization"))

	var resp struct {
		Code int                      `json:"code"`
		Data pkgcopilot.QuotaResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, 0, resp.Code)
	require.Equal(t, 5, resp.Data.QuotaSnapshots.Chat.Used)
	require.Equal(t, 9, resp.Data.QuotaSnapshots.PremiumInteractions.Remaining)
}
