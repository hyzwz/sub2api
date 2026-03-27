package copilot

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultModels_ExposeCuratedClaudeModels(t *testing.T) {
	t.Parallel()

	models := DefaultModels()
	byID := make(map[string]Model, len(models))
	for _, model := range models {
		byID[model.ID] = model
	}

	require.Equal(t, "claude-sonnet-4.5", DefaultTestModel)
	require.Contains(t, byID, "claude-3.5-sonnet")
	require.Contains(t, byID, "claude-3.7-sonnet")
	require.Contains(t, byID, "claude-sonnet-4")
	require.Contains(t, byID, "claude-sonnet-4.5")
	require.Contains(t, byID, "claude-opus-4.1")
}

func TestDefaultModels_ReturnsIndependentCopy(t *testing.T) {
	t.Parallel()

	models := DefaultModels()
	require.NotEmpty(t, models)
	originalLen := len(models)

	originalFirstID := models[0].ID
	models[0].ID = "mutated"
	models = append(models, Model{ID: "extra"})

	reloaded := DefaultModels()
	require.Equal(t, originalFirstID, reloaded[0].ID)
	require.Len(t, reloaded, originalLen)
	require.NotContains(t, reloaded, Model{ID: "extra"})
}

func TestDefaultModelIDs_ReturnsIndependentCopy(t *testing.T) {
	t.Parallel()

	models := DefaultModels()
	ids := DefaultModelIDs()
	require.NotEmpty(t, ids)

	original := models[0].ID
	ids[0] = "mutated"

	require.Equal(t, original, DefaultModels()[0].ID)
}

func TestNormalizeClaudeModelID_ToCopilotModelID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty stays empty", input: "", want: ""},
		{name: "versioned sonnet 3.5", input: "claude-3-5-sonnet-20241022", want: "claude-3.5-sonnet"},
		{name: "versioned sonnet 3.7", input: "claude-3-7-sonnet-20250219", want: "claude-3.7-sonnet"},
		{name: "versioned sonnet 4", input: "claude-sonnet-4-20250514", want: "claude-sonnet-4"},
		{name: "short sonnet 4.5", input: "claude-sonnet-4-5", want: "claude-sonnet-4.5"},
		{name: "versioned sonnet 4.5", input: "claude-sonnet-4-5-20250929", want: "claude-sonnet-4.5"},
		{name: "short opus 4.1", input: "claude-opus-4-1", want: "claude-opus-4.1"},
		{name: "versioned opus 4.1", input: "claude-opus-4-1-20250805", want: "claude-opus-4.1"},
		{name: "unknown passes through", input: "claude-sonnet-5", want: "claude-sonnet-5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, NormalizeClaudeModelID(tt.input))
		})
	}
}

func TestDenormalizeClaudeModelID_FromCopilotModelID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty stays empty", input: "", want: ""},
		{name: "copilot sonnet 3.5", input: "claude-3.5-sonnet", want: "claude-3-5-sonnet-20241022"},
		{name: "copilot sonnet 3.7", input: "claude-3.7-sonnet", want: "claude-3-7-sonnet-20250219"},
		{name: "copilot sonnet 4", input: "claude-sonnet-4", want: "claude-sonnet-4-20250514"},
		{name: "copilot sonnet 4.5", input: "claude-sonnet-4.5", want: "claude-sonnet-4-5-20250929"},
		{name: "copilot opus 4.1", input: "claude-opus-4.1", want: "claude-opus-4-1-20250805"},
		{name: "unknown passes through", input: "claude-haiku-4.5", want: "claude-haiku-4.5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, DenormalizeClaudeModelID(tt.input))
		})
	}
}

func TestQuotaResponse_UnmarshalSnapshots(t *testing.T) {
	t.Parallel()

	var resp QuotaResponse
	err := json.Unmarshal([]byte(`{
		"quota_reset_date":"2026-03-31T00:00:00Z",
		"quota_snapshots":{
			"chat":{"used":12,"remaining":88,"total":100},
			"completions":{"used":3,"remaining":17,"total":20},
			"premium_interactions":{"used":9,"remaining":1,"total":10}
		}
	}`), &resp)
	require.NoError(t, err)
	require.Equal(t, "2026-03-31T00:00:00Z", resp.QuotaResetDate)
	require.Equal(t, 12, resp.QuotaSnapshots.Chat.Used)
	require.Equal(t, 17, resp.QuotaSnapshots.Completions.Remaining)
	require.Equal(t, 10, resp.QuotaSnapshots.PremiumInteractions.Total)
}
