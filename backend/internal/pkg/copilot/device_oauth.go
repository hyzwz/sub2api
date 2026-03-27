package copilot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	GitHubDeviceCodeURL  = "https://github.com/login/device/code"
	GitHubDeviceTokenURL = "https://github.com/login/oauth/access_token"
	GitHubUserInfoURL    = "https://api.github.com/user"
)

type DeviceOAuthEndpoints struct {
	DeviceCodeURL string
	TokenURL      string
	UserInfoURL   string
}

func DefaultDeviceOAuthEndpoints() DeviceOAuthEndpoints {
	return DeviceOAuthEndpoints{
		DeviceCodeURL: GitHubDeviceCodeURL,
		TokenURL:      GitHubDeviceTokenURL,
		UserInfoURL:   GitHubUserInfoURL,
	}
}

type DeviceCodeResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type GitHubAccessTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	Scope       string `json:"scope,omitempty"`
}

type DevicePollState string

const (
	DevicePollStateAuthorized           DevicePollState = "authorized"
	DevicePollStateAuthorizationPending DevicePollState = "authorization_pending"
	DevicePollStateSlowDown             DevicePollState = "slow_down"
	DevicePollStateExpiredToken         DevicePollState = "expired_token"
	DevicePollStateAccessDenied         DevicePollState = "access_denied"
	DevicePollStateUnknownError         DevicePollState = "unknown_error"
)

type DevicePollResponse struct {
	State            DevicePollState            `json:"state"`
	Token            *GitHubAccessTokenResponse `json:"token,omitempty"`
	Error            string                     `json:"error,omitempty"`
	ErrorDescription string                     `json:"error_description,omitempty"`
}

type GitHubUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
}

type DeviceOAuthClient struct {
	httpClient *http.Client
	endpoints  DeviceOAuthEndpoints
}

func NewDeviceOAuthClient(httpClient *http.Client, endpoints DeviceOAuthEndpoints) *DeviceOAuthClient {
	defaults := DefaultDeviceOAuthEndpoints()
	if strings.TrimSpace(endpoints.DeviceCodeURL) == "" {
		endpoints.DeviceCodeURL = defaults.DeviceCodeURL
	}
	if strings.TrimSpace(endpoints.TokenURL) == "" {
		endpoints.TokenURL = defaults.TokenURL
	}
	if strings.TrimSpace(endpoints.UserInfoURL) == "" {
		endpoints.UserInfoURL = defaults.UserInfoURL
	}
	return &DeviceOAuthClient{
		httpClient: effectiveHTTPClient(httpClient),
		endpoints:  endpoints,
	}
}

func ParseDeviceCodeResponse(body []byte) (DeviceCodeResponse, error) {
	var resp DeviceCodeResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return DeviceCodeResponse{}, err
	}
	if strings.TrimSpace(resp.DeviceCode) == "" {
		return DeviceCodeResponse{}, fmt.Errorf("missing device_code")
	}
	if strings.TrimSpace(resp.UserCode) == "" {
		return DeviceCodeResponse{}, fmt.Errorf("missing user_code")
	}
	if strings.TrimSpace(resp.VerificationURI) == "" {
		return DeviceCodeResponse{}, fmt.Errorf("missing verification_uri")
	}
	if resp.ExpiresIn <= 0 {
		return DeviceCodeResponse{}, fmt.Errorf("missing expires_in")
	}
	return resp, nil
}

func ParseDevicePollResponse(body []byte) (DevicePollResponse, error) {
	var raw struct {
		AccessToken      string `json:"access_token"`
		TokenType        string `json:"token_type"`
		Scope            string `json:"scope,omitempty"`
		Error            string `json:"error,omitempty"`
		ErrorDescription string `json:"error_description,omitempty"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return DevicePollResponse{}, err
	}
	if strings.TrimSpace(raw.AccessToken) != "" {
		return DevicePollResponse{
			State: DevicePollStateAuthorized,
			Token: &GitHubAccessTokenResponse{
				AccessToken: raw.AccessToken,
				TokenType:   raw.TokenType,
				Scope:       raw.Scope,
			},
		}, nil
	}
	if strings.TrimSpace(raw.Error) == "" {
		return DevicePollResponse{}, fmt.Errorf("missing poll state")
	}

	state := DevicePollStateUnknownError
	switch raw.Error {
	case string(DevicePollStateAuthorizationPending):
		state = DevicePollStateAuthorizationPending
	case string(DevicePollStateSlowDown):
		state = DevicePollStateSlowDown
	case string(DevicePollStateExpiredToken):
		state = DevicePollStateExpiredToken
	case string(DevicePollStateAccessDenied):
		state = DevicePollStateAccessDenied
	}
	return DevicePollResponse{
		State:            state,
		Error:            raw.Error,
		ErrorDescription: raw.ErrorDescription,
	}, nil
}

func ParseGitHubUser(body []byte) (GitHubUser, error) {
	var user GitHubUser
	if err := json.Unmarshal(body, &user); err != nil {
		return GitHubUser{}, err
	}
	if strings.TrimSpace(user.Login) == "" {
		return GitHubUser{}, fmt.Errorf("missing login")
	}
	if user.ID <= 0 {
		return GitHubUser{}, fmt.Errorf("missing id")
	}
	return user, nil
}

func (c *DeviceOAuthClient) RequestDeviceCode(ctx context.Context, clientID, scope string) (DeviceCodeResponse, error) {
	form := url.Values{}
	form.Set("client_id", clientID)
	if strings.TrimSpace(scope) != "" {
		form.Set("scope", scope)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoints.DeviceCodeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return DeviceCodeResponse{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return DeviceCodeResponse{}, err
	}
	body, err := readResponseBody(resp)
	if err != nil {
		return DeviceCodeResponse{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return DeviceCodeResponse{}, httpStatusError(resp, body)
	}
	return ParseDeviceCodeResponse(body)
}

func (c *DeviceOAuthClient) PollAccessToken(ctx context.Context, clientID, deviceCode string) (DevicePollResponse, error) {
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("device_code", strings.TrimSpace(deviceCode))
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoints.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return DevicePollResponse{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return DevicePollResponse{}, err
	}
	body, err := readResponseBody(resp)
	if err != nil {
		return DevicePollResponse{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return DevicePollResponse{}, httpStatusError(resp, body)
	}
	return ParseDevicePollResponse(body)
}

func (c *DeviceOAuthClient) GetUser(ctx context.Context, accessToken string) (GitHubUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoints.UserInfoURL, nil)
	if err != nil {
		return GitHubUser{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(accessToken))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return GitHubUser{}, err
	}
	body, err := readResponseBody(resp)
	if err != nil {
		return GitHubUser{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return GitHubUser{}, httpStatusError(resp, body)
	}
	return ParseGitHubUser(body)
}

func effectiveHTTPClient(httpClient *http.Client) *http.Client {
	if httpClient != nil {
		return httpClient
	}
	return http.DefaultClient
}

func readResponseBody(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func httpStatusError(resp *http.Response, body []byte) error {
	message := strings.TrimSpace(string(body))
	if message == "" {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, message)
}
