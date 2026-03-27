package copilot

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveAPIBaseURL(t *testing.T) {
	t.Parallel()

	resp := TokenExchangeResponse{Endpoints: TokenExchangeEndpoints{API: "https://exchange.githubcopilot.test/"}}

	require.Equal(t, "https://custom.example.com", ResolveAPIBaseURL("https://custom.example.com/", resp))
	require.Equal(t, "https://exchange.githubcopilot.test", ResolveAPIBaseURL("", resp))
	require.Equal(t, DefaultAPIBaseURL, ResolveAPIBaseURL("", TokenExchangeResponse{}))
}

func TestApplyAuthHeaders(t *testing.T) {
	t.Parallel()

	req, err := http.NewRequest(http.MethodGet, "https://api.githubcopilot.com/models", nil)
	require.NoError(t, err)

	ApplyAuthHeaders(req, " copilot-token ")

	require.Equal(t, "Bearer copilot-token", req.Header.Get("Authorization"))
	require.Equal(t, "application/json", req.Header.Get("Accept"))
	require.Equal(t, "conversation-edits", req.Header.Get("Openai-Intent"))
	require.Equal(t, DefaultOpenCodeUserAgent, req.Header.Get("User-Agent"))
	require.Empty(t, req.Header.Get("Editor-Version"))
	require.Empty(t, req.Header.Get("Editor-Plugin-Version"))
	require.Empty(t, req.Header.Get("Copilot-Integration-Id"))
	require.Empty(t, req.Header.Get("x-github-api-version"))
}
