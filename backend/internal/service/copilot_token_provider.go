package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
)

const (
	copilotTokenCacheSkew = 5 * time.Minute
	copilotTokenLockTTL   = 30 * time.Second
)

type copilotTokenExchanger interface {
	ExchangeToken(ctx context.Context, githubToken string) (pkgcopilot.TokenExchangeResponse, error)
}

type CopilotTokenProvider struct {
	accountRepo AccountRepository
	tokenCache  GeminiTokenCache
	exchanger   copilotTokenExchanger
	now         func() time.Time
}

func NewCopilotTokenProvider(
	accountRepo AccountRepository,
	tokenCache GeminiTokenCache,
	exchanger copilotTokenExchanger,
) *CopilotTokenProvider {
	if exchanger == nil {
		exchanger = pkgcopilot.NewTokenClient(nil, pkgcopilot.DefaultTokenEndpoints())
	}
	return &CopilotTokenProvider{
		accountRepo: accountRepo,
		tokenCache:  tokenCache,
		exchanger:   exchanger,
		now:         time.Now,
	}
}

func (p *CopilotTokenProvider) GetAccessToken(ctx context.Context, account *Account) (string, error) {
	if account == nil {
		return "", errors.New("account is nil")
	}
	if account.Platform != PlatformCopilot || (account.Type != AccountTypeSetupToken && account.Type != AccountTypeOAuth) {
		return "", errors.New("not a copilot oauth/setup-token account")
	}

	cacheKey := CopilotTokenCacheKey(account)
	if p.tokenCache != nil {
		if token, err := p.tokenCache.GetAccessToken(ctx, cacheKey); err == nil && strings.TrimSpace(token) != "" {
			return token, nil
		}
	}

	githubToken := strings.TrimSpace(account.GetCredential("github_token"))
	if githubToken == "" {
		return "", errors.New("github_token not found in credentials")
	}

	if p.tokenCache != nil {
		locked, err := p.tokenCache.AcquireRefreshLock(ctx, cacheKey, copilotTokenLockTTL)
		if err == nil && locked {
			defer func() { _ = p.tokenCache.ReleaseRefreshLock(ctx, cacheKey) }()
		}
	}

	resp, err := p.exchanger.ExchangeToken(ctx, githubToken)
	if err != nil {
		return "", err
	}

	token := strings.TrimSpace(resp.Token)
	if token == "" {
		return "", errors.New("token exchange returned empty token")
	}

	if p.tokenCache != nil {
		ttl := p.cacheTTL(resp)
		_ = p.tokenCache.SetAccessToken(ctx, cacheKey, token, ttl)
	}

	return token, nil
}

func (p *CopilotTokenProvider) cacheTTL(resp pkgcopilot.TokenExchangeResponse) time.Duration {
	now := time.Now()
	if p != nil && p.now != nil {
		now = p.now()
	}
	expiresAt := time.Unix(resp.ExpiresAt, 0)
	until := time.Until(expiresAt)
	if p != nil && p.now != nil {
		until = expiresAt.Sub(now)
	}
	switch {
	case until > copilotTokenCacheSkew:
		return until - copilotTokenCacheSkew
	case until > 0:
		return until
	default:
		return time.Minute
	}
}

func CopilotTokenCacheKey(account *Account) string {
	if account == nil {
		return "copilot:account:0"
	}
	return "copilot:account:" + strconv.FormatInt(account.ID, 10)
}
