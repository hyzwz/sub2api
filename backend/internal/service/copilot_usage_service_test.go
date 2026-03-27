package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/stretchr/testify/require"
)

func TestCopilotUsageFetcherFetchUsageMapsQuotaSnapshots(t *testing.T) {
	t.Parallel()

	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body: io.NopCloser(strings.NewReader(`{
				"quota_reset_date":"2026-03-31T00:00:00Z",
				"quota_snapshots":{
					"chat":{"used":12,"remaining":88,"total":100},
					"completions":{"used":3,"remaining":17,"total":20},
					"premium_interactions":{"used":9,"remaining":1,"total":10}
				}
			}`)),
			Header: make(http.Header),
		},
	}
	provider := NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-short-lived",
			ExpiresAt: time.Now().Add(time.Hour).Unix(),
		},
	})
	fetcher := NewCopilotUsageFetcher(NewCopilotGatewayService(provider, upstream))
	account := &Account{
		ID:       701,
		Platform: PlatformCopilot,
		Type:     AccountTypeSetupToken,
		Credentials: map[string]any{
			"github_token": "ghu_source",
			"base_url":     "https://copilot-proxy.example.com",
		},
	}

	usage, err := fetcher.FetchUsage(context.Background(), account)
	require.NoError(t, err)
	require.NotNil(t, usage)
	require.NotNil(t, usage.FiveHour)
	require.Equal(t, 12.0, usage.FiveHour.Utilization)
	require.Equal(t, int64(12), usage.FiveHour.UsedRequests)
	require.Equal(t, int64(100), usage.FiveHour.LimitRequests)
	require.NotNil(t, usage.FiveHour.ResetsAt)
}
