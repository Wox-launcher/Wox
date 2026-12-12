package ai

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"wox/common"
)

// Output indexes cover text, reasoning and functions together. A function's
// item ID identifies stream events, while call_id links the tool result.
type responsesStream struct {
	stream  *sseReader
	items   []responseItem
	emitted bool
	pending *common.ChatStreamData
}

type responseItem struct {
	index     int
	raw       json.RawMessage
	Type      string `json:"type"`
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Content   []struct {
		Text    string `json:"text"`
		Refusal string `json:"refusal"`
	} `json:"content"`
	Summary []struct {
		Text string `json:"text"`
	} `json:"summary"`
	text, reasoning string
}

type responseEvent struct {
	Type      string             `json:"type"`
	Index     int                `json:"output_index"`
	Delta     string             `json:"delta"`
	Arguments string             `json:"arguments"`
	Message   string             `json:"message"`
	Error     *openAIStreamError `json:"error"`
	Item      json.RawMessage    `json:"item"`
	Response  struct {
		Output     []json.RawMessage  `json:"output"`
		Error      *openAIStreamError `json:"error"`
		Incomplete struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
	} `json:"response"`
}

// Keep sparse or interleaved output in provider order without allocating
// according to a remote-supplied index.
func (s *responsesStream) item(index int) *responseItem {
	pos, found := slices.BinarySearchFunc(s.items, index, func(item responseItem, target int) int { return cmp.Compare(item.index, target) })
	if !found {
		s.items = slices.Insert(s.items, pos, responseItem{index: index})
	}
	return &s.items[pos]
}

// Complete items supersede deltas. Some gateways only send the final snapshot.
func (item *responseItem) complete(raw json.RawMessage) error {
	var completed responseItem
	if err := json.Unmarshal(raw, &completed); err != nil {
		return err
	}
	completed.index = item.index
	completed.raw = raw
	for _, part := range completed.Content {
		completed.text += part.Text + part.Refusal
	}
	for _, part := range completed.Summary {
		completed.reasoning += part.Text
	}
	if completed.text == "" {
		completed.text = item.text
	}
	if completed.reasoning == "" {
		completed.reasoning = item.reasoning
	}
	*item = completed
	return nil
}

// Consume bookkeeping events internally. Empty progress events are normal,
// and must not count against the chat loop's empty-chunk retry budget.
func (s *responsesStream) Receive(ctx context.Context) (data common.ChatStreamData, err error) {
	if ctx.Err() != nil {
		s.stream.close()
		return data, ctx.Err()
	}
	if s.pending != nil {
		result := s.pending
		s.pending = nil
		return *result, nil
	}
	defer func() {
		if err != nil || data.Status == common.ChatStreamStatusStreamed || s.pending != nil {
			s.stream.close()
		}
	}()
	for {
		if err := ctx.Err(); err != nil {
			return data, err
		}
		raw, err := s.stream.nextEvent()
		if errors.Is(err, io.EOF) {
			return data, io.ErrUnexpectedEOF
		}
		if err != nil {
			return data, err
		}
		var event responseEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			return data, err
		}
		if event.Error != nil {
			return data, errors.New(event.Error.Message)
		}
		if event.Response.Error != nil {
			return data, errors.New(event.Response.Error.Message)
		}
		switch event.Type {
		case "response.output_text.delta", "response.refusal.delta":
			s.item(event.Index).text += event.Delta
		case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
			s.item(event.Index).reasoning += event.Delta
		case "response.output_item.added", "response.output_item.done":
			item := s.item(event.Index)
			if err := item.complete(event.Item); err != nil {
				return data, err
			}
			if event.Type == "response.output_item.added" {
				item.raw = nil
				if item.Type != "function_call" {
					continue
				}
			}
		case "response.function_call_arguments.delta":
			s.item(event.Index).Arguments += event.Delta
		case "response.function_call_arguments.done":
			s.item(event.Index).Arguments = event.Arguments
		case "response.completed":
			if len(event.Response.Output) > 0 {
				s.items = nil
				for i, output := range event.Response.Output {
					if err := s.item(i).complete(output); err != nil {
						return data, err
					}
				}
			}
			final, err := s.snapshot(ctx, true)
			if err != nil || s.emitted {
				return final, err
			}
			// A gateway may send only response.completed. AI Chat uses the
			// first streaming update to separate assistant turns after a tool.
			s.pending = &final
			return s.snapshot(ctx, false)
		case "error", "response.failed", "response.incomplete", "response.cancelled":
			return data, fmt.Errorf("%s: %s", event.Type, strings.TrimSpace(event.Message+" "+event.Response.Incomplete.Reason))
		default:
			continue
		}
		s.emitted = true
		return s.snapshot(ctx, false)
	}
}

// Expose cumulative text and tool progress, but never dispatch partial calls.
func (s *responsesStream) snapshot(ctx context.Context, final bool) (common.ChatStreamData, error) {
	data := common.ChatStreamData{Status: common.ChatStreamStatusStreaming}
	var calls []openAIAccumulatedToolCall
	var output []json.RawMessage
	for _, item := range s.items {
		data.Data += item.text
		data.Reasoning += item.reasoning
		if item.Type == "function_call" {
			if final {
				if item.CallID == "" || item.Name == "" {
					return common.ChatStreamData{}, errors.New("incomplete Responses function call")
				}
				calls = append(calls, openAIAccumulatedToolCall{ID: item.CallID, Name: item.Name, Arguments: item.Arguments})
			} else {
				data.ToolCalls = append(data.ToolCalls, common.ToolCallInfo{Id: item.CallID, Name: item.Name, Delta: item.Arguments, Status: common.ToolCallStatusStreaming})
			}
		}
		if final && len(item.raw) > 0 && (item.Type == "reasoning" || item.Type == "message" || item.Type == "function_call") {
			output = append(output, item.raw)
		}
	}
	if final {
		data.Status = common.ChatStreamStatusStreamed
		data.ToolCalls = completedToolCalls(ctx, calls)
		// Reject the whole batch before the tool executor can perform any side effects.
		seen := make(map[string]bool, len(calls))
		for _, call := range data.ToolCalls {
			if call.Status == common.ToolCallStatusFailed || seen[call.Id] {
				return common.ChatStreamData{}, errors.New("invalid or duplicate Responses function call")
			}
			seen[call.Id] = true
		}
		if len(calls) > 0 && len(output) == len(s.items) {
			data.ProviderOutput = output
		}
	}
	return data, nil
}
