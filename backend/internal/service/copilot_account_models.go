package service

import pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"

func CopilotAvailableModels(account *Account) []pkgcopilot.Model {
	if account == nil {
		return pkgcopilot.DefaultModels()
	}

	mapping := account.GetModelMapping()
	if len(mapping) == 0 {
		return pkgcopilot.DefaultModels()
	}

	defaults := pkgcopilot.DefaultModels()
	byID := make(map[string]pkgcopilot.Model, len(defaults))
	for _, model := range defaults {
		byID[model.ID] = model
	}

	models := make([]pkgcopilot.Model, 0, len(mapping))
	for requestedModel := range mapping {
		if model, ok := byID[requestedModel]; ok {
			models = append(models, model)
			continue
		}
		models = append(models, pkgcopilot.Model{
			ID:          requestedModel,
			Type:        "model",
			DisplayName: requestedModel,
		})
	}
	return models
}

func ResolveCopilotForwardModel(account *Account, requestedModel string) string {
	if account == nil {
		return pkgcopilot.NormalizeClaudeModelID(requestedModel)
	}

	mappedModel, matched := account.ResolveMappedModel(requestedModel)
	if matched {
		return mappedModel
	}
	return pkgcopilot.NormalizeClaudeModelID(requestedModel)
}
