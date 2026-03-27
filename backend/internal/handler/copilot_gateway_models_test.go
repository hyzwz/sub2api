package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGatewayHandlerModels_ForcedCopilotReturnsCopilotDefaults(t *testing.T) {
	gin.SetMode(gin.TestMode)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest(http.MethodGet, "/copilot/v1/models", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxkey.ForcePlatform, service.PlatformCopilot))
	c.Request = req
	c.Set("force_platform", service.PlatformCopilot)

	h := &GatewayHandler{}
	h.Models(c)

	require.Equal(t, http.StatusOK, rec.Code)

	var resp struct {
		Object string             `json:"object"`
		Data   []pkgcopilot.Model `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, "list", resp.Object)
	require.Equal(t, pkgcopilot.DefaultModels(), resp.Data)
}
