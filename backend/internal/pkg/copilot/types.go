package copilot

import "strings"

// Model represents a Copilot model entry exposed to admin and testing flows.
type Model struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	DisplayName string `json:"display_name"`
	CreatedAt   string `json:"created_at"`
}

// defaultModels is the curated Claude-capable model list exposed for Copilot accounts.
var defaultModels = []Model{
	{ID: "claude-3.5-sonnet", Type: "model", DisplayName: "Claude 3.5 Sonnet", CreatedAt: "2024-10-22T00:00:00Z"},
	{ID: "claude-3.7-sonnet", Type: "model", DisplayName: "Claude 3.7 Sonnet", CreatedAt: "2025-02-19T00:00:00Z"},
	{ID: "claude-sonnet-4", Type: "model", DisplayName: "Claude Sonnet 4", CreatedAt: "2025-05-14T00:00:00Z"},
	{ID: "claude-sonnet-4.5", Type: "model", DisplayName: "Claude Sonnet 4.5", CreatedAt: "2025-09-29T00:00:00Z"},
	{ID: "claude-opus-4.1", Type: "model", DisplayName: "Claude Opus 4.1", CreatedAt: "2025-08-05T00:00:00Z"},
}

const DefaultTestModel = "claude-sonnet-4.5"

func DefaultModels() []Model {
	models := make([]Model, len(defaultModels))
	copy(models, defaultModels)
	return models
}

func DefaultModelIDs() []string {
	ids := make([]string, len(defaultModels))
	for i, model := range defaultModels {
		ids[i] = model.ID
	}
	return ids
}

var claudeToCopilotModelIDs = map[string]string{
	"claude-3-5-sonnet-20241022": "claude-3.5-sonnet",
	"claude-3-7-sonnet-20250219": "claude-3.7-sonnet",
	"claude-sonnet-4-20250514":   "claude-sonnet-4",
	"claude-sonnet-4-5":          "claude-sonnet-4.5",
	"claude-sonnet-4-5-20250929": "claude-sonnet-4.5",
	"claude-opus-4-1":            "claude-opus-4.1",
	"claude-opus-4-1-20250805":   "claude-opus-4.1",
}

var copilotToClaudeModelIDs = map[string]string{
	"claude-3.5-sonnet": "claude-3-5-sonnet-20241022",
	"claude-3.7-sonnet": "claude-3-7-sonnet-20250219",
	"claude-sonnet-4":   "claude-sonnet-4-20250514",
	"claude-sonnet-4.5": "claude-sonnet-4-5-20250929",
	"claude-opus-4.1":   "claude-opus-4-1-20250805",
}

func NormalizeClaudeModelID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if mapped, ok := claudeToCopilotModelIDs[id]; ok {
		return mapped
	}
	return id
}

func DenormalizeClaudeModelID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if mapped, ok := copilotToClaudeModelIDs[id]; ok {
		return mapped
	}
	return id
}

type QuotaSnapshot struct {
	Used      int `json:"used"`
	Remaining int `json:"remaining"`
	Total     int `json:"total"`
}

type QuotaSnapshots struct {
	Chat                QuotaSnapshot `json:"chat"`
	Completions         QuotaSnapshot `json:"completions"`
	PremiumInteractions QuotaSnapshot `json:"premium_interactions"`
}

type QuotaResponse struct {
	QuotaResetDate string         `json:"quota_reset_date"`
	QuotaSnapshots QuotaSnapshots `json:"quota_snapshots"`
}
