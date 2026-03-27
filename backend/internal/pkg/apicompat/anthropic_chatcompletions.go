package apicompat

import "encoding/json"

func AnthropicToChatCompletions(req *AnthropicRequest) (*ChatCompletionsRequest, error) {
	responsesReq, err := AnthropicToResponses(req)
	if err != nil {
		return nil, err
	}
	return ResponsesToChatCompletionsRequest(responsesReq)
}

func ResponsesToChatCompletionsRequest(req *ResponsesRequest) (*ChatCompletionsRequest, error) {
	if req == nil {
		return &ChatCompletionsRequest{}, nil
	}

	out := &ChatCompletionsRequest{
		Model:           req.Model,
		Temperature:     req.Temperature,
		TopP:            req.TopP,
		Stream:          req.Stream,
		ToolChoice:      req.ToolChoice,
		ServiceTier:     req.ServiceTier,
		ReasoningEffort: "high",
	}
	if req.MaxOutputTokens != nil {
		v := *req.MaxOutputTokens
		out.MaxTokens = &v
	}
	if req.Reasoning != nil && req.Reasoning.Effort != "" {
		out.ReasoningEffort = req.Reasoning.Effort
	}

	var inputItems []ResponsesInputItem
	if len(req.Input) > 0 {
		if err := json.Unmarshal(req.Input, &inputItems); err != nil {
			return nil, err
		}
	}
	messages, err := responsesInputToChatMessages(inputItems)
	if err != nil {
		return nil, err
	}
	out.Messages = messages
	out.Tools = responsesToolsToChatTools(req.Tools)
	return out, nil
}

func responsesInputToChatMessages(items []ResponsesInputItem) ([]ChatMessage, error) {
	out := make([]ChatMessage, 0, len(items))
	for _, item := range items {
		switch item.Type {
		case "":
			content, err := responsesContentToChatContent(item.Content)
			if err != nil {
				return nil, err
			}
			out = append(out, ChatMessage{
				Role:    item.Role,
				Content: content,
			})
		case "function_call":
			out = append(out, ChatMessage{
				Role: "assistant",
				ToolCalls: []ChatToolCall{{
					ID:   fromResponsesCallID(item.CallID),
					Type: "function",
					Function: ChatFunctionCall{
						Name:      item.Name,
						Arguments: item.Arguments,
					},
				}},
			})
		case "function_call_output":
			content, _ := json.Marshal(item.Output)
			out = append(out, ChatMessage{
				Role:       "tool",
				ToolCallID: fromResponsesCallID(item.CallID),
				Content:    content,
			})
		}
	}
	return out, nil
}

func responsesContentToChatContent(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return nil, nil
	}

	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return json.Marshal(text)
	}

	var parts []ResponsesContentPart
	if err := json.Unmarshal(raw, &parts); err != nil {
		return nil, err
	}

	chatParts := make([]ChatContentPart, 0, len(parts))
	for _, part := range parts {
		switch part.Type {
		case "input_text", "output_text":
			chatParts = append(chatParts, ChatContentPart{
				Type: "text",
				Text: part.Text,
			})
		case "input_image":
			chatParts = append(chatParts, ChatContentPart{
				Type: "image_url",
				ImageURL: &ChatImageURL{
					URL: part.ImageURL,
				},
			})
		}
	}
	return json.Marshal(chatParts)
}

func responsesToolsToChatTools(tools []ResponsesTool) []ChatTool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]ChatTool, 0, len(tools))
	for _, tool := range tools {
		if tool.Type != "function" {
			continue
		}
		out = append(out, ChatTool{
			Type: "function",
			Function: &ChatFunction{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  tool.Parameters,
				Strict:      tool.Strict,
			},
		})
	}
	return out
}

func ChatCompletionsToAnthropic(resp *ChatCompletionsResponse, model string) *AnthropicResponse {
	out := &AnthropicResponse{
		ID:    resp.ID,
		Type:  "message",
		Role:  "assistant",
		Model: model,
	}

	if len(resp.Choices) == 0 {
		out.Content = []AnthropicContentBlock{{Type: "text", Text: ""}}
		return out
	}

	choice := resp.Choices[0]
	blocks := make([]AnthropicContentBlock, 0, 4)
	if choice.Message.ReasoningContent != "" {
		blocks = append(blocks, AnthropicContentBlock{
			Type:     "thinking",
			Thinking: choice.Message.ReasoningContent,
		})
	}
	appendChatMessageContentAsAnthropicBlocks(&blocks, choice.Message.Content)
	for _, toolCall := range choice.Message.ToolCalls {
		inputJSON, _ := json.Marshal(map[string]any{})
		if toolCall.Function.Arguments != "" {
			inputJSON = json.RawMessage(toolCall.Function.Arguments)
		}
		blocks = append(blocks, AnthropicContentBlock{
			Type:  "tool_use",
			ID:    toolCall.ID,
			Name:  toolCall.Function.Name,
			Input: inputJSON,
		})
	}
	if len(blocks) == 0 {
		blocks = append(blocks, AnthropicContentBlock{Type: "text", Text: ""})
	}
	out.Content = blocks

	switch choice.FinishReason {
	case "length":
		out.StopReason = "max_tokens"
	case "tool_calls":
		out.StopReason = "tool_use"
	default:
		out.StopReason = "end_turn"
	}

	if resp.Usage != nil {
		out.Usage = AnthropicUsage{
			InputTokens:          resp.Usage.PromptTokens,
			OutputTokens:         resp.Usage.CompletionTokens,
			CacheReadInputTokens: 0,
		}
		if resp.Usage.PromptTokensDetails != nil {
			out.Usage.CacheReadInputTokens = resp.Usage.PromptTokensDetails.CachedTokens
		}
	}

	return out
}

func appendChatMessageContentAsAnthropicBlocks(blocks *[]AnthropicContentBlock, raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}

	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		if text != "" {
			*blocks = append(*blocks, AnthropicContentBlock{Type: "text", Text: text})
		}
		return
	}

	var parts []ChatContentPart
	if err := json.Unmarshal(raw, &parts); err != nil {
		return
	}
	for _, part := range parts {
		if part.Type == "text" && part.Text != "" {
			*blocks = append(*blocks, AnthropicContentBlock{Type: "text", Text: part.Text})
		}
	}
}
