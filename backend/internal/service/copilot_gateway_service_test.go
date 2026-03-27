package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type openCodeVersionServiceStub struct {
	userAgent string
}

func (s openCodeVersionServiceStub) UserAgent() string {
	return s.userAgent
}

func TestCopilotGatewayServiceFetchQuotaUsesCopilotTokenAndBaseURL(t *testing.T) {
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
	svc := NewCopilotGatewayService(provider, upstream)
	account := &Account{
		ID:          101,
		Platform:    PlatformCopilot,
		Type:        AccountTypeSetupToken,
		Concurrency: 2,
		Credentials: map[string]any{
			"github_token": "ghu_source",
			"base_url":     "https://copilot-proxy.example.com",
		},
	}

	quota, err := svc.FetchQuota(context.Background(), account)
	require.NoError(t, err)
	require.NotNil(t, quota)
	require.Equal(t, "2026-03-31T00:00:00Z", quota.QuotaResetDate)
	require.Equal(t, 12, quota.QuotaSnapshots.Chat.Used)
	require.Equal(t, 1, quota.QuotaSnapshots.PremiumInteractions.Remaining)

	require.NotNil(t, upstream.lastReq)
	require.Equal(t, "https://copilot-proxy.example.com/quota", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer copilot-short-lived", upstream.lastReq.Header.Get("Authorization"))
}

func TestCopilotGatewayServiceFetchQuotaUsesOpenCodeVersionUserAgent(t *testing.T) {
	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"quota_snapshots":{}}`)),
			Header:     make(http.Header),
		},
	}
	provider := NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-short-lived",
			ExpiresAt: time.Now().Add(time.Hour).Unix(),
		},
	})
	svc := NewCopilotGatewayService(provider, upstream)
	svc.openCodeVersionService = openCodeVersionServiceStub{userAgent: "opencode/1.2.3"}

	account := &Account{
		ID:       104,
		Platform: PlatformCopilot,
		Type:     AccountTypeSetupToken,
		Credentials: map[string]any{
			"github_token": "ghu_source",
			"base_url":     "https://copilot-proxy.example.com",
		},
	}

	_, err := svc.FetchQuota(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "opencode/1.2.3", upstream.lastReq.Header.Get("User-Agent"))
}

func TestCopilotGatewayServiceFetchQuotaRejectsNonCopilotAccount(t *testing.T) {
	svc := NewCopilotGatewayService(NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{}), &httpUpstreamRecorder{})

	_, err := svc.FetchQuota(context.Background(), &Account{
		ID:       102,
		Platform: PlatformOpenAI,
		Type:     AccountTypeOAuth,
	})
	require.ErrorContains(t, err, "not a copilot account")
}

func TestCopilotGatewayServiceForwardChatCompletionsRewritesModelAndProxiesResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"id":"chatcmpl-1","object":"chat.completion","model":"claude-sonnet-4.5"}`)),
			Header: http.Header{
				"Content-Type": []string{"application/json"},
				"X-Request-Id": []string{"copilot-req-1"},
			},
		},
	}
	provider := NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-short-lived",
			ExpiresAt: time.Now().Add(time.Hour).Unix(),
		},
	})
	svc := NewCopilotGatewayService(provider, upstream)
	account := &Account{
		ID:          103,
		Platform:    PlatformCopilot,
		Type:        AccountTypeSetupToken,
		Concurrency: 2,
		Credentials: map[string]any{
			"github_token": "ghu_source",
			"base_url":     "https://copilot-proxy.example.com",
			"model_mapping": map[string]any{
				"claude-sonnet-4-5-20250929": "claude-sonnet-4.5",
			},
		},
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(
		http.MethodPost,
		"/copilot/v1/chat/completions",
		bytes.NewReader([]byte(`{"model":"claude-sonnet-4-5-20250929","messages":[{"role":"user","content":"hi"}],"stream":false}`)),
	)
	c.Request.Header.Set("Accept", "application/json")

	result, err := svc.ForwardChatCompletions(c.Request.Context(), c, account, []byte(`{"model":"claude-sonnet-4-5-20250929","messages":[{"role":"user","content":"hi"}],"stream":false}`))
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"id":"chatcmpl-1","object":"chat.completion","model":"claude-sonnet-4.5"}`, rec.Body.String())

	require.NotNil(t, upstream.lastReq)
	require.Equal(t, "https://copilot-proxy.example.com/chat/completions", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer copilot-short-lived", upstream.lastReq.Header.Get("Authorization"))
	require.Equal(t, "application/json", upstream.lastReq.Header.Get("Accept"))
	require.Equal(t, "claude-sonnet-4.5", gjson.GetBytes(upstream.lastBody, "model").String())
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.Equal(t, "copilot-req-1", rec.Header().Get("X-Request-Id"))
}

func TestCopilotGatewayServiceForwardMessagesConvertsAnthropicRequestAndResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body: io.NopCloser(strings.NewReader(`{
				"id":"chatcmpl-2",
				"object":"chat.completion",
				"model":"claude-sonnet-4.5",
				"choices":[{"index":0,"message":{"role":"assistant","content":"hello from copilot"},"finish_reason":"stop"}],
				"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14}
			}`)),
			Header: http.Header{
				"Content-Type": []string{"application/json"},
				"X-Request-Id": []string{"copilot-req-2"},
			},
		},
	}
	provider := NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-short-lived",
			ExpiresAt: time.Now().Add(time.Hour).Unix(),
		},
	})
	svc := NewCopilotGatewayService(provider, upstream)
	account := &Account{
		ID:          104,
		Platform:    PlatformCopilot,
		Type:        AccountTypeSetupToken,
		Concurrency: 2,
		Credentials: map[string]any{
			"github_token": "ghu_source",
			"base_url":     "https://copilot-proxy.example.com",
			"model_mapping": map[string]any{
				"claude-sonnet-4-5-20250929": "claude-sonnet-4.5",
			},
		},
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"claude-sonnet-4-5-20250929","max_tokens":256,"messages":[{"role":"user","content":"hi"}],"stream":false}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/copilot/v1/messages", bytes.NewReader(body))
	c.Request.Header.Set("Accept", "application/json")

	result, err := svc.ForwardMessages(c.Request.Context(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, http.StatusOK, rec.Code)

	require.NotNil(t, upstream.lastReq)
	require.Equal(t, "https://copilot-proxy.example.com/chat/completions", upstream.lastReq.URL.String())
	require.Equal(t, "claude-sonnet-4.5", gjson.GetBytes(upstream.lastBody, "model").String())
	require.Equal(t, "user", gjson.GetBytes(upstream.lastBody, "messages.0.role").String())
	require.Equal(t, "hi", gjson.GetBytes(upstream.lastBody, "messages.0.content").String())

	require.Equal(t, "message", gjson.Get(rec.Body.String(), "type").String())
	require.Equal(t, "assistant", gjson.Get(rec.Body.String(), "role").String())
	require.Equal(t, "claude-sonnet-4-5-20250929", gjson.Get(rec.Body.String(), "model").String())
	require.Equal(t, "hello from copilot", gjson.Get(rec.Body.String(), "content.0.text").String())
	require.Equal(t, int64(10), gjson.Get(rec.Body.String(), "usage.input_tokens").Int())
	require.Equal(t, int64(4), gjson.Get(rec.Body.String(), "usage.output_tokens").Int())
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
}

func TestCopilotGatewayServiceForwardMessagesStreamingConvertsChatChunksToAnthropicSSE(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body: io.NopCloser(strings.NewReader(strings.Join([]string{
				`data: {"id":"chatcmpl-3","object":"chat.completion.chunk","model":"claude-sonnet-4.5","choices":[{"index":0,"delta":{"role":"assistant"}}]}`,
				`data: {"id":"chatcmpl-3","object":"chat.completion.chunk","model":"claude-sonnet-4.5","choices":[{"index":0,"delta":{"content":"hello"}}]}`,
				`data: {"id":"chatcmpl-3","object":"chat.completion.chunk","model":"claude-sonnet-4.5","choices":[{"index":0,"delta":{"content":" world"}}]}`,
				`data: {"id":"chatcmpl-3","object":"chat.completion.chunk","model":"claude-sonnet-4.5","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17}}`,
				`data: [DONE]`,
				"",
			}, "\n"))),
			Header: http.Header{
				"Content-Type": []string{"text/event-stream"},
				"X-Request-Id": []string{"copilot-req-3"},
			},
		},
	}
	provider := NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-short-lived",
			ExpiresAt: time.Now().Add(time.Hour).Unix(),
		},
	})
	svc := NewCopilotGatewayService(provider, upstream)
	account := &Account{
		ID:          105,
		Platform:    PlatformCopilot,
		Type:        AccountTypeSetupToken,
		Concurrency: 2,
		Credentials: map[string]any{
			"github_token": "ghu_source",
			"base_url":     "https://copilot-proxy.example.com",
			"model_mapping": map[string]any{
				"claude-sonnet-4-5-20250929": "claude-sonnet-4.5",
			},
		},
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"claude-sonnet-4-5-20250929","max_tokens":256,"messages":[{"role":"user","content":"hi"}],"stream":true}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/copilot/v1/messages", bytes.NewReader(body))
	c.Request.Header.Set("Accept", "text/event-stream")

	result, err := svc.ForwardMessages(c.Request.Context(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.True(t, result.Stream)

	require.NotNil(t, upstream.lastReq)
	require.Equal(t, "https://copilot-proxy.example.com/chat/completions", upstream.lastReq.URL.String())
	require.Equal(t, true, gjson.GetBytes(upstream.lastBody, "stream").Bool())

	respBody := rec.Body.String()
	require.Contains(t, respBody, "event: message_start")
	require.Contains(t, respBody, `"type":"content_block_delta"`)
	require.Contains(t, respBody, `"text":"hello"`)
	require.Contains(t, respBody, `"text":" world"`)
	require.Contains(t, respBody, `"stop_reason":"end_turn"`)
	require.Contains(t, respBody, "event: message_stop")
	require.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))
	require.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
}

func TestCopilotGatewayServiceForwardResponsesUsesResponsesEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body: io.NopCloser(strings.NewReader(`{
				"id":"resp_123",
				"object":"response",
				"model":"gpt-5.1-codex",
				"output":[{"type":"output_text","text":"hello from copilot responses"}]
			}`)),
			Header: http.Header{
				"Content-Type": []string{"application/json"},
				"X-Request-Id": []string{"copilot-resp-1"},
			},
		},
	}
	provider := NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-short-lived",
			ExpiresAt: time.Now().Add(time.Hour).Unix(),
		},
	})
	svc := NewCopilotGatewayService(provider, upstream)
	account := &Account{
		ID:          106,
		Platform:    PlatformCopilot,
		Type:        AccountTypeSetupToken,
		Concurrency: 2,
		Credentials: map[string]any{
			"github_token": "ghu_source",
			"base_url":     "https://copilot-proxy.example.com",
		},
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"gpt-5.1-codex","input":"hi","stream":false}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/copilot/v1/responses", bytes.NewReader(body))
	c.Request.Header.Set("Accept", "application/json")

	result, err := svc.ForwardResponses(c.Request.Context(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, upstream.lastReq)
	require.Equal(t, "https://copilot-proxy.example.com/responses", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer copilot-short-lived", upstream.lastReq.Header.Get("Authorization"))
	require.JSONEq(t, `{"id":"resp_123","object":"response","model":"gpt-5.1-codex","output":[{"type":"output_text","text":"hello from copilot responses"}]}`, rec.Body.String())
}

func TestCopilotGatewayServiceForwardResponsesRewritesMappedModel(t *testing.T) {
	gin.SetMode(gin.TestMode)

	upstream := &httpUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"id":"resp_124","object":"response","model":"claude-sonnet-4.5"}`)),
			Header:     http.Header{"Content-Type": []string{"application/json"}},
		},
	}
	provider := NewCopilotTokenProvider(nil, nil, &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-short-lived",
			ExpiresAt: time.Now().Add(time.Hour).Unix(),
		},
	})
	svc := NewCopilotGatewayService(provider, upstream)
	account := &Account{
		ID:          107,
		Platform:    PlatformCopilot,
		Type:        AccountTypeSetupToken,
		Concurrency: 2,
		Credentials: map[string]any{
			"github_token": "ghu_source",
			"base_url":     "https://copilot-proxy.example.com",
			"model_mapping": map[string]any{
				"claude-sonnet-4-5-20250929": "claude-sonnet-4.5",
			},
		},
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"claude-sonnet-4-5-20250929","input":"hi","stream":false}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/copilot/v1/responses", bytes.NewReader(body))
	c.Request.Header.Set("Accept", "application/json")

	_, err := svc.ForwardResponses(c.Request.Context(), c, account, body)
	require.NoError(t, err)
	require.Equal(t, "claude-sonnet-4.5", gjson.GetBytes(upstream.lastBody, "model").String())
}
