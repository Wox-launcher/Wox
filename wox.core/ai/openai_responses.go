package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"wox/common"
	"wox/i18n"
	"wox/util"
)

// ChatStream selects the endpoint for this model only. Other OpenAI-compatible
// adapters continue to use the shared Chat Completions implementation.
func (p *OpenAIProvider) ChatStream(ctx context.Context, model common.Model, history []common.Conversation, opts common.ChatOptions) (ChatStream, error) {
	switch openAIFormat(p.connectContext, model.Name) {
	case common.AIProtocolChatCompletions:
		return p.OpenAIBaseProvider.ChatStream(ctx, model, history, opts)
	case common.AIProtocolResponses:
	default:
		return nil, errors.New("invalid OpenAI API format")
	}
	util.GetLogger().Debug(ctx, fmt.Sprintf("AI: responses stream with model: %s, conversations: %d, tools: %d", model.Name, len(history), len(opts.Tools)))
	body, err := p.buildResponsesBody(ctx, model, history, opts)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	resp, err := p.doRequest(ctx, http.MethodPost, "responses", nil, data, "text/event-stream")
	if err != nil {
		return nil, err
	}
	return &responsesStream{stream: newSSEReader(resp.Body)}, nil
}

// Use stateless function calling so the same Wox tools and permissions apply
// on both transports. Optional schema fields must remain optional.
func (p *OpenAIProvider) buildResponsesBody(ctx context.Context, model common.Model, history []common.Conversation, opts common.ChatOptions) (map[string]any, error) {
	input, err := responsesInput(history)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"model": model.Name, "input": input, "stream": true, "store": false}
	if len(opts.Tools) > 0 {
		tools := make([]map[string]any, 0, len(opts.Tools))
		for _, t := range opts.Tools {
			tools = append(tools, map[string]any{"type": "function", "name": t.Name, "description": t.Description, "parameters": toolInputSchema(t), "strict": false})
		}
		body["tools"] = tools
		body["tool_choice"] = "auto"
		if catalogID(p.connectContext) == "openai" {
			body["include"] = []string{"reasoning.encrypted_content"}
		}
	}
	if err := mergeResponsesParameters(ctx, body, opts); err != nil {
		return nil, err
	}
	return body, nil
}

// Keep existing command overrides working when Auto moves to Responses.
// Preserve raw JSON numbers and reject aliases that would shadow each other.
func mergeResponsesParameters(ctx context.Context, body map[string]any, opts common.ChatOptions) error {
	if err := mergeChatParameters(ctx, body, opts.ExtraBody); err != nil {
		return err
	}
	conflict := func(key string) error {
		return fmt.Errorf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_ai_command_extra_body_conflict"), key)
	}
	for key := range body {
		switch strings.ToLower(key) {
		case "previous_response_id", "conversation", "background", "prompt", "instructions":
			return conflict(key)
		}
	}
	for _, old := range []string{"max_tokens", "max_completion_tokens"} {
		if value, ok := body[old]; ok {
			if _, exists := body["max_output_tokens"]; exists {
				return conflict(old)
			}
			body["max_output_tokens"] = value
			delete(body, old)
		}
	}
	effort, legacy := body["reasoning_effort"]
	if opts.ReasoningEffort != "" {
		if legacy {
			return conflict("reasoning_effort")
		}
		effort = opts.ReasoningEffort
	}
	if legacy || opts.ReasoningEffort != "" {
		reasoning := map[string]json.RawMessage{}
		if raw, ok := body["reasoning"].(json.RawMessage); ok {
			if json.Unmarshal(raw, &reasoning) != nil || reasoning == nil || reasoning["effort"] != nil {
				return conflict("reasoning.effort")
			}
		}
		encoded, err := json.Marshal(effort)
		if err != nil {
			return err
		}
		reasoning["effort"] = encoded
		body["reasoning"] = reasoning
		delete(body, "reasoning_effort")
	}
	return nil
}

// Reuse the provider's ordered output items during a live tool loop. Saved
// history has only portable messages and calls, so reconstruct those separately.
func responsesInput(history []common.Conversation) ([]any, error) {
	input := make([]any, 0, len(history))
	replayed := false
	for _, c := range history {
		if c.Role == common.ConversationRoleTool {
			t := c.ToolCallInfo
			if !replayed {
				input = append(input, map[string]any{"type": "function_call", "call_id": t.Id, "name": t.Name, "arguments": t.Delta})
			}
			input = append(input, map[string]any{"type": "function_call_output", "call_id": t.Id, "output": t.Response})
			continue
		}
		replayed = false
		switch c.Role {
		case common.ConversationRoleAssistant:
			if len(c.ProviderOutput) > 0 {
				for _, item := range c.ProviderOutput {
					input = append(input, item)
				}
				replayed = true
				continue
			}
			if c.Text == "" {
				continue
			}
		case common.ConversationRoleUser:
			images, err := conversationImages(c)
			if err != nil {
				return nil, err
			}
			if len(images) > 0 {
				parts := []map[string]string{{"type": "input_text", "text": c.Text}}
				for _, image := range images {
					url, err := chatImageURL(image)
					if err != nil {
						return nil, fmt.Errorf("read chat image: %w", err)
					}
					parts = append(parts, map[string]string{"type": "input_image", "image_url": url})
				}
				input = append(input, map[string]any{"role": c.Role, "content": parts})
				continue
			}
		case common.ConversationRoleSystem:
		default:
			continue
		}
		input = append(input, map[string]any{"role": c.Role, "content": c.Text})
	}
	return input, nil
}
