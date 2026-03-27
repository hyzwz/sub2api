package copilot

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseTokenExchangeResponse(t *testing.T) {
	t.Parallel()

	resp, err := ParseTokenExchangeResponse([]byte(`{
		"token":"copilot-token",
		"expires_at":1742600000,
		"refresh_in":900,
		"endpoints":{"api":"https://api.githubcopilot.com"}
	}`))
	require.NoError(t, err)
	require.Equal(t, "copilot-token", resp.Token)
	require.EqualValues(t, 1742600000, resp.ExpiresAt)
	require.EqualValues(t, 900, resp.RefreshIn)
	require.Equal(t, "https://api.githubcopilot.com", resp.Endpoints.API)
}

func TestParseTokenExchangeResponse_RejectsMissingRequiredFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name: "missing expires_at",
			body: `{
				"token":"copilot-token",
				"refresh_in":900,
				"endpoints":{"api":"https://api.githubcopilot.com"}
			}`,
			wantErr: "missing expires_at",
		},
		{
			name: "missing endpoints api",
			body: `{
				"token":"copilot-token",
				"expires_at":1742600000,
				"refresh_in":900,
				"endpoints":{}
			}`,
			wantErr: "missing endpoints.api",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseTokenExchangeResponse([]byte(tt.body))
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestTokenClient_ExchangeToken(t *testing.T) {
	t.Parallel()

	var gotAuth string
	var gotAccept string

	client := NewTokenClient(newTestHTTPClient(func(r *http.Request) (*http.Response, error) {
		gotAuth = r.Header.Get("Authorization")
		gotAccept = r.Header.Get("Accept")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"token":"copilot-token","expires_at":1742600000,"refresh_in":900,"endpoints":{"api":"https://proxy.githubcopilot.test"}}`)),
		}, nil
	}), TokenEndpointsConfig{TokenURL: "https://api.github.test/copilot_internal/v2/token"})
	resp, err := client.ExchangeToken(context.Background(), "ghu_example")
	require.NoError(t, err)
	require.Equal(t, "token ghu_example", gotAuth)
	require.Equal(t, "application/json", gotAccept)
	require.Equal(t, "copilot-token", resp.Token)
	require.Equal(t, "https://proxy.githubcopilot.test", resp.Endpoints.API)
}
