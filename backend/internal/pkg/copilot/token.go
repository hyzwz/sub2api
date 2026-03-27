package copilot

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const GitHubCopilotTokenURL = "https://api.github.com/copilot_internal/v2/token"

type TokenEndpointsConfig struct {
	TokenURL string
}

func DefaultTokenEndpoints() TokenEndpointsConfig {
	return TokenEndpointsConfig{TokenURL: GitHubCopilotTokenURL}
}

type TokenExchangeResponse struct {
	Token     string                 `json:"token"`
	ExpiresAt int64                  `json:"expires_at"`
	RefreshIn int64                  `json:"refresh_in"`
	Endpoints TokenExchangeEndpoints `json:"endpoints"`
}

type TokenExchangeEndpoints struct {
	API string `json:"api"`
}

type TokenClient struct {
	httpClient *http.Client
	endpoints  TokenEndpointsConfig
}

func NewTokenClient(httpClient *http.Client, endpoints TokenEndpointsConfig) *TokenClient {
	defaults := DefaultTokenEndpoints()
	if strings.TrimSpace(endpoints.TokenURL) == "" {
		endpoints.TokenURL = defaults.TokenURL
	}
	return &TokenClient{
		httpClient: effectiveHTTPClient(httpClient),
		endpoints:  endpoints,
	}
}

func ParseTokenExchangeResponse(body []byte) (TokenExchangeResponse, error) {
	var resp TokenExchangeResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return TokenExchangeResponse{}, err
	}
	if strings.TrimSpace(resp.Token) == "" {
		return TokenExchangeResponse{}, fmt.Errorf("missing token")
	}
	if resp.ExpiresAt <= 0 {
		return TokenExchangeResponse{}, fmt.Errorf("missing expires_at")
	}
	if strings.TrimSpace(resp.Endpoints.API) == "" {
		return TokenExchangeResponse{}, fmt.Errorf("missing endpoints.api")
	}
	return resp, nil
}

func (c *TokenClient) ExchangeToken(ctx context.Context, githubToken string) (TokenExchangeResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoints.TokenURL, nil)
	if err != nil {
		return TokenExchangeResponse{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "token "+strings.TrimSpace(githubToken))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return TokenExchangeResponse{}, err
	}
	body, err := readResponseBody(resp)
	if err != nil {
		return TokenExchangeResponse{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TokenExchangeResponse{}, httpStatusError(resp, body)
	}
	return ParseTokenExchangeResponse(body)
}
