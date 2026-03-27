package apicompat

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChatChunkToAnthropicEvents_ReasoningStream(t *testing.T) {
	state := NewChatCompletionsToAnthropicState()
	state.Model = "claude-sonnet-4-5-20250929"

	events := ChatChunkToAnthropicEvents(&ChatCompletionsChunk{
		ID:      "chatcmpl-reasoning",
		Object:  "chat.completion.chunk",
		Created: 1700000000,
		Model:   "claude-sonnet-4.5",
		Choices: []ChatChunkChoice{{
			Index: 0,
			Delta: ChatDelta{
				ReasoningContent: ptrString("thinking..."),
			},
		}},
	}, state)

	require.Len(t, events, 3)
	assert.Equal(t, "message_start", events[0].Type)
	assert.Equal(t, "content_block_start", events[1].Type)
	assert.Equal(t, "thinking", events[1].ContentBlock.Type)
	assert.Equal(t, "content_block_delta", events[2].Type)
	assert.Equal(t, "thinking_delta", events[2].Delta.Type)
	assert.Equal(t, "thinking...", events[2].Delta.Thinking)
}

func TestChatChunkToAnthropicEvents_ToolCallStream(t *testing.T) {
	state := NewChatCompletionsToAnthropicState()
	state.Model = "claude-sonnet-4-5-20250929"

	events := ChatChunkToAnthropicEvents(&ChatCompletionsChunk{
		ID:      "chatcmpl-tool",
		Object:  "chat.completion.chunk",
		Created: 1700000000,
		Model:   "claude-sonnet-4.5",
		Choices: []ChatChunkChoice{{
			Index: 0,
			Delta: ChatDelta{
				ToolCalls: []ChatToolCall{{
					Index: ptrInt(0),
					ID:    "call_1",
					Type:  "function",
					Function: ChatFunctionCall{
						Name: "get_weather",
					},
				}},
			},
		}},
	}, state)

	require.Len(t, events, 2)
	assert.Equal(t, "message_start", events[0].Type)
	assert.Equal(t, "content_block_start", events[1].Type)
	assert.Equal(t, "tool_use", events[1].ContentBlock.Type)
	assert.Equal(t, "call_1", events[1].ContentBlock.ID)
	assert.Equal(t, "get_weather", events[1].ContentBlock.Name)

	events = ChatChunkToAnthropicEvents(&ChatCompletionsChunk{
		ID:      "chatcmpl-tool",
		Object:  "chat.completion.chunk",
		Created: 1700000001,
		Model:   "claude-sonnet-4.5",
		Choices: []ChatChunkChoice{{
			Index: 0,
			Delta: ChatDelta{
				ToolCalls: []ChatToolCall{{
					Index: ptrInt(0),
					Function: ChatFunctionCall{
						Arguments: `{"city":"NYC"}`,
					},
				}},
			},
		}},
	}, state)

	require.Len(t, events, 1)
	assert.Equal(t, "content_block_delta", events[0].Type)
	assert.Equal(t, "input_json_delta", events[0].Delta.Type)
	assert.Equal(t, `{"city":"NYC"}`, events[0].Delta.PartialJSON)

	finishReason := "tool_calls"
	events = ChatChunkToAnthropicEvents(&ChatCompletionsChunk{
		ID:      "chatcmpl-tool",
		Object:  "chat.completion.chunk",
		Created: 1700000002,
		Model:   "claude-sonnet-4.5",
		Choices: []ChatChunkChoice{{
			Index:        0,
			Delta:        ChatDelta{},
			FinishReason: &finishReason,
		}},
	}, state)

	require.Len(t, events, 1)
	assert.Equal(t, "content_block_stop", events[0].Type)

	final := FinalizeChatCompletionsAnthropicStream(state)
	require.Len(t, final, 2)
	assert.Equal(t, "message_delta", final[0].Type)
	assert.Equal(t, "tool_use", final[0].Delta.StopReason)
	assert.Equal(t, "message_stop", final[1].Type)
}

func ptrString(v string) *string { return &v }
func ptrInt(v int) *int          { return &v }
