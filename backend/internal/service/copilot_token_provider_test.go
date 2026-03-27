//go:build unit

package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/stretchr/testify/require"
)

type copilotTokenCacheStub struct {
	mu              sync.Mutex
	tokens          map[string]string
	getErr          error
	setErr          error
	lockErr         error
	lockAcquired    bool
	getCalled       int32
	setCalled       int32
	lockCalled      int32
	unlockCalled    int32
	lastSetTTL      time.Duration
	lastSetCacheKey string
}

func newCopilotTokenCacheStub() *copilotTokenCacheStub {
	return &copilotTokenCacheStub{
		tokens:       make(map[string]string),
		lockAcquired: true,
	}
}

func (s *copilotTokenCacheStub) GetAccessToken(_ context.Context, cacheKey string) (string, error) {
	atomic.AddInt32(&s.getCalled, 1)
	if s.getErr != nil {
		return "", s.getErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokens[cacheKey], nil
}

func (s *copilotTokenCacheStub) SetAccessToken(_ context.Context, cacheKey string, token string, ttl time.Duration) error {
	atomic.AddInt32(&s.setCalled, 1)
	if s.setErr != nil {
		return s.setErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[cacheKey] = token
	s.lastSetTTL = ttl
	s.lastSetCacheKey = cacheKey
	return nil
}

func (s *copilotTokenCacheStub) DeleteAccessToken(context.Context, string) error { return nil }

func (s *copilotTokenCacheStub) AcquireRefreshLock(_ context.Context, _ string, _ time.Duration) (bool, error) {
	atomic.AddInt32(&s.lockCalled, 1)
	if s.lockErr != nil {
		return false, s.lockErr
	}
	return s.lockAcquired, nil
}

func (s *copilotTokenCacheStub) ReleaseRefreshLock(context.Context, string) error {
	atomic.AddInt32(&s.unlockCalled, 1)
	return nil
}

type copilotExchangeClientStub struct {
	resp      pkgcopilot.TokenExchangeResponse
	err       error
	called    int32
	lastToken string
}

func (s *copilotExchangeClientStub) ExchangeToken(_ context.Context, githubToken string) (pkgcopilot.TokenExchangeResponse, error) {
	atomic.AddInt32(&s.called, 1)
	s.lastToken = githubToken
	if s.err != nil {
		return pkgcopilot.TokenExchangeResponse{}, s.err
	}
	return s.resp, nil
}

func TestCopilotTokenProvider_Guards(t *testing.T) {
	t.Parallel()

	provider := NewCopilotTokenProvider(nil, nil, nil)

	t.Run("nil account", func(t *testing.T) {
		token, err := provider.GetAccessToken(context.Background(), nil)
		require.ErrorContains(t, err, "account is nil")
		require.Empty(t, token)
	})

	t.Run("non copilot platform", func(t *testing.T) {
		account := &Account{Platform: PlatformOpenAI, Type: AccountTypeSetupToken}
		token, err := provider.GetAccessToken(context.Background(), account)
		require.ErrorContains(t, err, "not a copilot oauth/setup-token account")
		require.Empty(t, token)
	})

	t.Run("unsupported account type", func(t *testing.T) {
		account := &Account{Platform: PlatformCopilot, Type: AccountTypeAPIKey}
		token, err := provider.GetAccessToken(context.Background(), account)
		require.ErrorContains(t, err, "not a copilot oauth/setup-token account")
		require.Empty(t, token)
	})
}

func TestCopilotTokenProvider_CacheHit(t *testing.T) {
	t.Parallel()

	cache := newCopilotTokenCacheStub()
	account := &Account{
		ID:       101,
		Platform: PlatformCopilot,
		Type:     AccountTypeSetupToken,
		Credentials: map[string]any{
			"github_token": "ghu_source",
		},
	}
	cacheKey := CopilotTokenCacheKey(account)
	cache.tokens[cacheKey] = "cached-copilot-token"

	provider := NewCopilotTokenProvider(nil, cache, &copilotExchangeClientStub{})

	token, err := provider.GetAccessToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "cached-copilot-token", token)
	require.Equal(t, int32(1), atomic.LoadInt32(&cache.getCalled))
}

func TestCopilotTokenProvider_ExchangeUsesGitHubTokenAndCachesResult(t *testing.T) {
	t.Parallel()

	cache := newCopilotTokenCacheStub()
	exchange := &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-short-lived",
			ExpiresAt: time.Now().Add(45 * time.Minute).Unix(),
			RefreshIn: 900,
			Endpoints: pkgcopilot.TokenExchangeEndpoints{API: "https://api.githubcopilot.test"},
		},
	}
	account := &Account{
		ID:       102,
		Platform: PlatformCopilot,
		Type:     AccountTypeSetupToken,
		Credentials: map[string]any{
			"github_token": "ghu_source_token",
			"base_url":     "https://custom-proxy.example.com",
		},
	}

	provider := NewCopilotTokenProvider(nil, cache, exchange)

	token, err := provider.GetAccessToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "copilot-short-lived", token)
	require.Equal(t, "ghu_source_token", exchange.lastToken)
	require.Equal(t, "copilot-short-lived", cache.tokens[CopilotTokenCacheKey(account)])
	require.Greater(t, cache.lastSetTTL, 0*time.Second)
}

func TestCopilotTokenProvider_AcceptsOAuthAccounts(t *testing.T) {
	t.Parallel()

	cache := newCopilotTokenCacheStub()
	exchange := &copilotExchangeClientStub{
		resp: pkgcopilot.TokenExchangeResponse{
			Token:     "copilot-from-oauth",
			ExpiresAt: time.Now().Add(45 * time.Minute).Unix(),
			RefreshIn: 900,
			Endpoints: pkgcopilot.TokenExchangeEndpoints{API: "https://api.githubcopilot.test"},
		},
	}
	account := &Account{
		ID:       105,
		Platform: PlatformCopilot,
		Type:     AccountTypeOAuth,
		Credentials: map[string]any{
			"github_token": "ghu_oauth_source_token",
		},
	}

	provider := NewCopilotTokenProvider(nil, cache, exchange)

	token, err := provider.GetAccessToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "copilot-from-oauth", token)
	require.Equal(t, "ghu_oauth_source_token", exchange.lastToken)
}

func TestCopilotTokenProvider_MissingGitHubToken(t *testing.T) {
	t.Parallel()

	provider := NewCopilotTokenProvider(nil, newCopilotTokenCacheStub(), &copilotExchangeClientStub{})
	account := &Account{
		ID:       103,
		Platform: PlatformCopilot,
		Type:     AccountTypeSetupToken,
	}

	token, err := provider.GetAccessToken(context.Background(), account)
	require.ErrorContains(t, err, "github_token not found")
	require.Empty(t, token)
}

func TestCopilotTokenProvider_ExchangeErrorPropagates(t *testing.T) {
	t.Parallel()

	provider := NewCopilotTokenProvider(nil, newCopilotTokenCacheStub(), &copilotExchangeClientStub{
		err: errors.New("exchange failed"),
	})
	account := &Account{
		ID:       104,
		Platform: PlatformCopilot,
		Type:     AccountTypeSetupToken,
		Credentials: map[string]any{
			"github_token": "ghu_source_token",
		},
	}

	token, err := provider.GetAccessToken(context.Background(), account)
	require.ErrorContains(t, err, "exchange failed")
	require.Empty(t, token)
}
