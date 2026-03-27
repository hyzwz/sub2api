package copilot

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newTestHTTPClient(fn roundTripFunc) *http.Client {
	return &http.Client{Transport: fn}
}

func TestParseDeviceCodeResponse(t *testing.T) {
	t.Parallel()

	resp, err := ParseDeviceCodeResponse([]byte(`{
		"device_code":"device-123",
		"user_code":"ABCD-EFGH",
		"verification_uri":"https://github.com/login/device",
		"verification_uri_complete":"https://github.com/login/device?user_code=ABCD-EFGH",
		"expires_in":900,
		"interval":5
	}`))
	require.NoError(t, err)
	require.Equal(t, "device-123", resp.DeviceCode)
	require.Equal(t, "ABCD-EFGH", resp.UserCode)
	require.Equal(t, 900, resp.ExpiresIn)
	require.Equal(t, 5, resp.Interval)
}

func TestParseDeviceCodeResponse_RejectsMissingExpiry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name: "missing expires_in",
			body: `{
				"device_code":"device-123",
				"user_code":"ABCD-EFGH",
				"verification_uri":"https://github.com/login/device",
				"interval":5
			}`,
			wantErr: "missing expires_in",
		},
		{
			name: "non-positive expires_in",
			body: `{
				"device_code":"device-123",
				"user_code":"ABCD-EFGH",
				"verification_uri":"https://github.com/login/device",
				"expires_in":0,
				"interval":5
			}`,
			wantErr: "missing expires_in",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseDeviceCodeResponse([]byte(tt.body))
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestParseDevicePollResponse_ClassifiesStates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		body      string
		wantState DevicePollState
		wantToken string
	}{
		{name: "authorized", body: `{"access_token":"gho_123","token_type":"bearer","scope":"read:user"}`, wantState: DevicePollStateAuthorized, wantToken: "gho_123"},
		{name: "authorization pending", body: `{"error":"authorization_pending"}`, wantState: DevicePollStateAuthorizationPending},
		{name: "slow down", body: `{"error":"slow_down"}`, wantState: DevicePollStateSlowDown},
		{name: "expired token", body: `{"error":"expired_token"}`, wantState: DevicePollStateExpiredToken},
		{name: "access denied", body: `{"error":"access_denied"}`, wantState: DevicePollStateAccessDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := ParseDevicePollResponse([]byte(tt.body))
			require.NoError(t, err)
			require.Equal(t, tt.wantState, resp.State)
			if tt.wantToken != "" {
				require.NotNil(t, resp.Token)
				require.Equal(t, tt.wantToken, resp.Token.AccessToken)
			} else {
				require.Nil(t, resp.Token)
			}
		})
	}
}

func TestDeviceOAuthClient_RequestDeviceCode(t *testing.T) {
	t.Parallel()

	var gotMethod string
	var gotAccept string
	var gotClientID string
	var gotScope string

	client := NewDeviceOAuthClient(newTestHTTPClient(func(r *http.Request) (*http.Response, error) {
		gotMethod = r.Method
		gotAccept = r.Header.Get("Accept")
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		values, err := url.ParseQuery(string(body))
		require.NoError(t, err)
		gotClientID = values.Get("client_id")
		gotScope = values.Get("scope")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"device_code":"device-123","user_code":"ABCD-EFGH","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`)),
		}, nil
	}), DeviceOAuthEndpoints{
		DeviceCodeURL: "https://github.test/login/device/code",
		TokenURL:      "https://github.test/login/oauth/access_token",
	})

	resp, err := client.RequestDeviceCode(context.Background(), "client-123", "read:user")
	require.NoError(t, err)
	require.Equal(t, http.MethodPost, gotMethod)
	require.Equal(t, "application/json", gotAccept)
	require.Equal(t, "client-123", gotClientID)
	require.Equal(t, "read:user", gotScope)
	require.Equal(t, "device-123", resp.DeviceCode)
}

func TestDeviceOAuthClient_PollAccessToken(t *testing.T) {
	t.Parallel()

	var gotGrantType string
	var gotDeviceCode string
	var gotClientID string

	client := NewDeviceOAuthClient(newTestHTTPClient(func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		values, err := url.ParseQuery(string(body))
		require.NoError(t, err)
		gotGrantType = values.Get("grant_type")
		gotDeviceCode = values.Get("device_code")
		gotClientID = values.Get("client_id")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"access_token":"gho_123","token_type":"bearer"}`)),
		}, nil
	}), DeviceOAuthEndpoints{
		TokenURL: "https://github.test/login/oauth/access_token",
	})

	resp, err := client.PollAccessToken(context.Background(), "client-123", "device-123")
	require.NoError(t, err)
	require.Equal(t, "urn:ietf:params:oauth:grant-type:device_code", gotGrantType)
	require.Equal(t, "device-123", gotDeviceCode)
	require.Equal(t, "client-123", gotClientID)
	require.Equal(t, DevicePollStateAuthorized, resp.State)
	require.NotNil(t, resp.Token)
	require.Equal(t, "gho_123", resp.Token.AccessToken)
}

func TestParseGitHubUser(t *testing.T) {
	t.Parallel()

	user, err := ParseGitHubUser([]byte(`{"id":12345,"login":"octocat","name":"The Octocat","email":"octo@example.com"}`))
	require.NoError(t, err)
	require.EqualValues(t, 12345, user.ID)
	require.Equal(t, "octocat", user.Login)
}

func TestDeviceOAuthClient_GetUser(t *testing.T) {
	t.Parallel()

	var gotAuth string
	var gotAccept string

	client := NewDeviceOAuthClient(newTestHTTPClient(func(r *http.Request) (*http.Response, error) {
		gotAuth = r.Header.Get("Authorization")
		gotAccept = r.Header.Get("Accept")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"id":12345,"login":"octocat"}`)),
		}, nil
	}), DeviceOAuthEndpoints{
		UserInfoURL: "https://api.github.test/user",
	})

	user, err := client.GetUser(context.Background(), "gho_example")
	require.NoError(t, err)
	require.Equal(t, "Bearer gho_example", gotAuth)
	require.Equal(t, "application/vnd.github+json", gotAccept)
	require.Equal(t, "octocat", user.Login)
}
