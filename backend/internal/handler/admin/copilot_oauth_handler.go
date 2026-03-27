package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

type CopilotOAuthHandler struct {
	copilotOAuthService *service.CopilotOAuthService
}

func NewCopilotOAuthHandler(copilotOAuthService *service.CopilotOAuthService) *CopilotOAuthHandler {
	return &CopilotOAuthHandler{copilotOAuthService: copilotOAuthService}
}

func (h *CopilotOAuthHandler) CreateDeviceCode(c *gin.Context) {
	resp, err := h.copilotOAuthService.RequestDeviceCode(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *CopilotOAuthHandler) PollToken(c *gin.Context) {
	var req struct {
		DeviceCode string `json:"device_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	resp, err := h.copilotOAuthService.PollDeviceCode(c.Request.Context(), req.DeviceCode)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	if resp != nil && resp.State == "authorized" && resp.Token != nil {
		response.Success(c, gin.H{
			"status":       "success",
			"access_token": resp.Token.AccessToken,
		})
		return
	}

	status := "pending"
	if resp != nil {
		switch resp.State {
		case "slow_down":
			status = "slow_down"
		case "expired_token", "access_denied", "unknown_error":
			status = "error"
		}
	}
	response.Success(c, gin.H{"status": status})
}
