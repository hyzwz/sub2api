package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type accountResponse struct {
	Code int            `json:"code"`
	Data accountPayload `json:"data"`
}

type accountPayload struct {
	ID          int64          `json:"id"`
	Platform    string         `json:"platform"`
	Type        string         `json:"type"`
	Credentials map[string]any `json:"credentials"`
}

type paginatedAccountsResponse struct {
	Code int `json:"code"`
	Data struct {
		Items []accountPayload `json:"items"`
	} `json:"data"`
}

func setupCopilotAccountRouter(adminSvc *stubAdminService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewAccountHandler(adminSvc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router.GET("/api/v1/admin/accounts", handler.List)
	router.GET("/api/v1/admin/accounts/:id", handler.GetByID)
	router.PUT("/api/v1/admin/accounts/:id", handler.Update)
	return router
}

func TestAccountHandlerGetByIDMasksCopilotGitHubToken(t *testing.T) {
	adminSvc := newStubAdminService()
	adminSvc.accounts = []service.Account{
		{
			ID:       41,
			Name:     "copilot-1",
			Platform: service.PlatformCopilot,
			Type:     service.AccountTypeSetupToken,
			Status:   service.StatusActive,
			Credentials: map[string]any{
				"github_token": "ghu_secret_token",
				"base_url":     "https://api.githubcopilot.com",
			},
		},
	}
	router := setupCopilotAccountRouter(adminSvc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts/41", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var resp accountResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, 0, resp.Code)
	require.Equal(t, service.PlatformCopilot, resp.Data.Platform)
	require.Equal(t, service.CopilotMaskedGitHubToken, resp.Data.Credentials["github_token"])
	require.Equal(t, "https://api.githubcopilot.com", resp.Data.Credentials["base_url"])
}

func TestAccountHandlerListMasksCopilotGitHubToken(t *testing.T) {
	adminSvc := newStubAdminService()
	adminSvc.accounts = []service.Account{
		{
			ID:       42,
			Name:     "copilot-2",
			Platform: service.PlatformCopilot,
			Type:     service.AccountTypeSetupToken,
			Status:   service.StatusActive,
			Credentials: map[string]any{
				"github_token": "ghu_secret_token",
			},
		},
	}
	router := setupCopilotAccountRouter(adminSvc)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var resp paginatedAccountsResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, 0, resp.Code)
	require.Len(t, resp.Data.Items, 1)
	require.Equal(t, service.CopilotMaskedGitHubToken, resp.Data.Items[0].Credentials["github_token"])
}

func TestAccountHandlerUpdatePreservesMaskedCopilotGitHubToken(t *testing.T) {
	adminSvc := newStubAdminService()
	adminSvc.accounts = []service.Account{
		{
			ID:       43,
			Name:     "copilot-3",
			Platform: service.PlatformCopilot,
			Type:     service.AccountTypeSetupToken,
			Status:   service.StatusActive,
			Credentials: map[string]any{
				"github_token": "ghu_existing_token",
				"base_url":     "https://api.githubcopilot.com",
			},
		},
	}
	router := setupCopilotAccountRouter(adminSvc)

	body := map[string]any{
		"credentials": map[string]any{
			"github_token": service.CopilotMaskedGitHubToken,
			"base_url":     "https://copilot-proxy.example.com",
		},
	}
	raw, err := json.Marshal(body)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/accounts/43", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, adminSvc.updatedAccounts, 1)
	require.Equal(t, "ghu_existing_token", adminSvc.updatedAccounts[0].Credentials["github_token"])
	require.Equal(t, "https://copilot-proxy.example.com", adminSvc.updatedAccounts[0].Credentials["base_url"])

	var resp accountResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, service.CopilotMaskedGitHubToken, resp.Data.Credentials["github_token"])
}

func TestAccountHandlerUpdateOverridesCopilotGitHubTokenWhenChanged(t *testing.T) {
	adminSvc := newStubAdminService()
	adminSvc.accounts = []service.Account{
		{
			ID:       44,
			Name:     "copilot-4",
			Platform: service.PlatformCopilot,
			Type:     service.AccountTypeSetupToken,
			Status:   service.StatusActive,
			Credentials: map[string]any{
				"github_token": "ghu_existing_token",
				"base_url":     "https://api.githubcopilot.com",
			},
		},
	}
	router := setupCopilotAccountRouter(adminSvc)

	body := map[string]any{
		"credentials": map[string]any{
			"github_token": "ghu_new_token",
			"base_url":     "https://copilot-proxy.example.com",
		},
	}
	raw, err := json.Marshal(body)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/accounts/44", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, adminSvc.updatedAccounts, 1)
	require.Equal(t, "ghu_new_token", adminSvc.updatedAccounts[0].Credentials["github_token"])
	require.Equal(t, "https://copilot-proxy.example.com", adminSvc.updatedAccounts[0].Credentials["base_url"])
}
