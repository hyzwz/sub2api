//go:build unit

package service

import "testing"

func TestResolveCopilotForwardModel_UsesExplicitMappingBeforeNormalization(t *testing.T) {
	account := &Account{
		Platform: PlatformCopilot,
		Type:     AccountTypeSetupToken,
		Credentials: map[string]any{
			"model_mapping": map[string]any{
				"claude-sonnet-4-5-20250929": "custom-upstream-model",
			},
		},
	}

	got := ResolveCopilotForwardModel(account, "claude-sonnet-4-5-20250929")
	if got != "custom-upstream-model" {
		t.Fatalf("ResolveCopilotForwardModel explicit mapping = %q, want custom-upstream-model", got)
	}
}

func TestResolveCopilotForwardModel_NormalizesClaudeNameWhenMappingMisses(t *testing.T) {
	account := &Account{
		Platform:    PlatformCopilot,
		Type:        AccountTypeSetupToken,
		Credentials: map[string]any{},
	}

	got := ResolveCopilotForwardModel(account, "claude-sonnet-4-5-20250929")
	if got != "claude-sonnet-4.5" {
		t.Fatalf("ResolveCopilotForwardModel normalization = %q, want claude-sonnet-4.5", got)
	}
}
