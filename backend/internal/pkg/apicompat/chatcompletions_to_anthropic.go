package apicompat

import "encoding/json"

// ChatCompletionsToAnthropicState tracks state for converting chat completion
// chunks into Anthropic SSE events.
type ChatCompletionsToAnthropicState struct {
	MessageStartSent bool
	MessageStopSent  bool

	ContentBlockIndex int
	ContentBlockOpen  bool
	CurrentBlockType  string

	ToolCallIndexToBlockIdx map[int]int

	InputTokens          int
	OutputTokens         int
	CacheReadInputTokens int

	ResponseID        string
	Model             string
	PendingStopReason string
}

func NewChatCompletionsToAnthropicState() *ChatCompletionsToAnthropicState {
	return &ChatCompletionsToAnthropicState{
		ToolCallIndexToBlockIdx: make(map[int]int),
	}
}

func ChatChunkToAnthropicEvents(chunk *ChatCompletionsChunk, state *ChatCompletionsToAnthropicState) []AnthropicStreamEvent {
	if chunk == nil || state == nil {
		return nil
	}

	if state.ResponseID == "" && chunk.ID != "" {
		state.ResponseID = chunk.ID
	}
	if state.Model == "" && chunk.Model != "" {
		state.Model = chunk.Model
	}
	if chunk.Usage != nil {
		state.InputTokens = chunk.Usage.PromptTokens
		state.OutputTokens = chunk.Usage.CompletionTokens
		if chunk.Usage.PromptTokensDetails != nil {
			state.CacheReadInputTokens = chunk.Usage.PromptTokensDetails.CachedTokens
		}
	}

	var events []AnthropicStreamEvent
	if !state.MessageStartSent {
		state.MessageStartSent = true
		events = append(events, AnthropicStreamEvent{
			Type: "message_start",
			Message: &AnthropicResponse{
				ID:      state.ResponseID,
				Type:    "message",
				Role:    "assistant",
				Content: []AnthropicContentBlock{},
				Model:   state.Model,
				Usage: AnthropicUsage{
					InputTokens:  0,
					OutputTokens: 0,
				},
			},
		})
	}

	if len(chunk.Choices) == 0 {
		return events
	}

	choice := chunk.Choices[0]
	if choice.Delta.ReasoningContent != nil && *choice.Delta.ReasoningContent != "" {
		events = append(events, chatToAnthHandleReasoningDelta(*choice.Delta.ReasoningContent, state)...)
	}
	for _, toolCall := range choice.Delta.ToolCalls {
		events = append(events, chatToAnthHandleToolCallDelta(toolCall, state)...)
	}
	if choice.Delta.Content != nil && *choice.Delta.Content != "" {
		events = append(events, chatToAnthHandleTextDelta(*choice.Delta.Content, state)...)
	}
	if choice.FinishReason != nil && *choice.FinishReason != "" {
		events = append(events, closeCurrentChatAnthropicBlock(state)...)
		state.PendingStopReason = mapChatFinishReasonToAnthropic(*choice.FinishReason)
	}
	return events
}

func FinalizeChatCompletionsAnthropicStream(state *ChatCompletionsToAnthropicState) []AnthropicStreamEvent {
	if state == nil || !state.MessageStartSent || state.MessageStopSent {
		return nil
	}

	var events []AnthropicStreamEvent
	events = append(events, closeCurrentChatAnthropicBlock(state)...)

	stopReason := state.PendingStopReason
	if stopReason == "" {
		stopReason = "end_turn"
	}
	events = append(events,
		AnthropicStreamEvent{
			Type: "message_delta",
			Delta: &AnthropicDelta{
				StopReason: stopReason,
			},
			Usage: &AnthropicUsage{
				InputTokens:          state.InputTokens,
				OutputTokens:         state.OutputTokens,
				CacheReadInputTokens: state.CacheReadInputTokens,
			},
		},
		AnthropicStreamEvent{Type: "message_stop"},
	)
	state.MessageStopSent = true
	return events
}

func chatToAnthHandleTextDelta(delta string, state *ChatCompletionsToAnthropicState) []AnthropicStreamEvent {
	var events []AnthropicStreamEvent
	if !state.ContentBlockOpen || state.CurrentBlockType != "text" {
		events = append(events, closeCurrentChatAnthropicBlock(state)...)
		idx := state.ContentBlockIndex
		state.ContentBlockOpen = true
		state.CurrentBlockType = "text"
		events = append(events, AnthropicStreamEvent{
			Type:  "content_block_start",
			Index: &idx,
			ContentBlock: &AnthropicContentBlock{
				Type: "text",
				Text: "",
			},
		})
	}
	idx := state.ContentBlockIndex
	events = append(events, AnthropicStreamEvent{
		Type:  "content_block_delta",
		Index: &idx,
		Delta: &AnthropicDelta{
			Type: "text_delta",
			Text: delta,
		},
	})
	return events
}

func chatToAnthHandleReasoningDelta(delta string, state *ChatCompletionsToAnthropicState) []AnthropicStreamEvent {
	var events []AnthropicStreamEvent
	if !state.ContentBlockOpen || state.CurrentBlockType != "thinking" {
		events = append(events, closeCurrentChatAnthropicBlock(state)...)
		idx := state.ContentBlockIndex
		state.ContentBlockOpen = true
		state.CurrentBlockType = "thinking"
		events = append(events, AnthropicStreamEvent{
			Type:  "content_block_start",
			Index: &idx,
			ContentBlock: &AnthropicContentBlock{
				Type:     "thinking",
				Thinking: "",
			},
		})
	}
	idx := state.ContentBlockIndex
	events = append(events, AnthropicStreamEvent{
		Type:  "content_block_delta",
		Index: &idx,
		Delta: &AnthropicDelta{
			Type:     "thinking_delta",
			Thinking: delta,
		},
	})
	return events
}

func chatToAnthHandleToolCallDelta(toolCall ChatToolCall, state *ChatCompletionsToAnthropicState) []AnthropicStreamEvent {
	idx := 0
	if toolCall.Index != nil {
		idx = *toolCall.Index
	}
	blockIdx, exists := state.ToolCallIndexToBlockIdx[idx]

	var events []AnthropicStreamEvent
	if !exists && (toolCall.ID != "" || toolCall.Function.Name != "") {
		events = append(events, closeCurrentChatAnthropicBlock(state)...)
		blockIdx = state.ContentBlockIndex
		state.ToolCallIndexToBlockIdx[idx] = blockIdx
		state.ContentBlockOpen = true
		state.CurrentBlockType = "tool_use"

		inputJSON, _ := json.Marshal(map[string]any{})
		events = append(events, AnthropicStreamEvent{
			Type:  "content_block_start",
			Index: &blockIdx,
			ContentBlock: &AnthropicContentBlock{
				Type:  "tool_use",
				ID:    toolCall.ID,
				Name:  toolCall.Function.Name,
				Input: inputJSON,
			},
		})
	}
	if toolCall.Function.Arguments != "" {
		events = append(events, AnthropicStreamEvent{
			Type:  "content_block_delta",
			Index: &blockIdx,
			Delta: &AnthropicDelta{
				Type:        "input_json_delta",
				PartialJSON: toolCall.Function.Arguments,
			},
		})
	}
	return events
}

func closeCurrentChatAnthropicBlock(state *ChatCompletionsToAnthropicState) []AnthropicStreamEvent {
	if state == nil || !state.ContentBlockOpen {
		return nil
	}
	idx := state.ContentBlockIndex
	state.ContentBlockOpen = false
	state.ContentBlockIndex++
	return []AnthropicStreamEvent{{
		Type:  "content_block_stop",
		Index: &idx,
	}}
}

func mapChatFinishReasonToAnthropic(reason string) string {
	switch reason {
	case "length":
		return "max_tokens"
	case "tool_calls":
		return "tool_use"
	default:
		return "end_turn"
	}
}
