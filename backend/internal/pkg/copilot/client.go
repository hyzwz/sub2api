package copilot

import (
	"net/http"
	"strings"
)

const DefaultAPIBaseURL = "https://api.githubcopilot.com"
const DefaultOpenCodeUserAgent = "opencode/0.0.0"

func ResolveAPIBaseURL(baseURL string, exchange TokenExchangeResponse) string {
	if strings.TrimSpace(baseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(baseURL), "/")
	}
	if strings.TrimSpace(exchange.Endpoints.API) != "" {
		return strings.TrimRight(strings.TrimSpace(exchange.Endpoints.API), "/")
	}
	return DefaultAPIBaseURL
}

func ApplyAuthHeaders(req *http.Request, token string) {
	if req == nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", DefaultOpenCodeUserAgent)
	req.Header.Set("Openai-Intent", "conversation-edits")
}
