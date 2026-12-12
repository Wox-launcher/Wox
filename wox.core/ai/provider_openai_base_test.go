package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"wox/common"
	"wox/common/jsonschema"
	"wox/network"
	"wox/setting"
	"wox/util"
)

func TestConvertToolsOmitsNonObjectProperties(t *testing.T) {
	provider := &OpenAIBaseProvider{}
	tools := provider.convertTools([]common.Tool{{
		Name:        "bash",
		Description: "run a command",
		Parameters: jsonschema.Definition{
			Type: jsonschema.Object,
			Properties: map[string]jsonschema.Definition{
				"command": {Type: jsonschema.String, Description: "shell command"},
				"timeout": {Type: jsonschema.Integer, Description: "seconds"},
				"names": {
					Type:        jsonschema.Array,
					Description: "tool names",
					Items:       &jsonschema.Definition{Type: jsonschema.String},
				},
			},
			Required: []string{"command"},
		},
	}})
	if len(tools) != 1 {
		t.Fatalf("converted tools = %d, want 1", len(tools))
	}

	data, err := json.Marshal(tools[0])
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	function, _ := payload["function"].(map[string]any)
	parameters, _ := function["parameters"].(map[string]any)
	properties, _ := parameters["properties"].(map[string]any)
	command, _ := properties["command"].(map[string]any)
	timeout, _ := properties["timeout"].(map[string]any)
	names, _ := properties["names"].(map[string]any)
	if _, ok := command["properties"]; ok {
		t.Fatalf("string property must not include properties: %s", data)
	}
	if _, ok := timeout["properties"]; ok {
		t.Fatalf("integer property must not include properties: %s", data)
	}
	if command["type"] != "string" || timeout["type"] != "integer" {
		t.Fatalf("property types = %s", data)
	}
	items, _ := names["items"].(map[string]any)
	if names["type"] != "array" || items["type"] != "string" {
		t.Fatalf("array property = %s", data)
	}
	if _, ok := items["properties"]; ok {
		t.Fatalf("array item string must not include properties: %s", data)
	}
}

func TestDeepSeekConversationReplayPreservesReasoning(t *testing.T) {
	provider := NewOpenAIBaseProvider(setting.AIProvider{Name: "deepseek", Host: "https://api.deepseek.com"})
	messages, convertErr := provider.convertConversations([]common.Conversation{
		{Role: common.ConversationRoleUser, Text: "weather"},
		{Role: common.ConversationRoleAssistant, Text: "Let me check.", Reasoning: "I need the weather tool."},
		{Role: common.ConversationRoleTool, ToolCallInfo: common.ToolCallInfo{Id: "call-1", Name: "weather", Delta: `{}`, Response: "sunny"}},
		{Role: common.ConversationRoleAssistant, Text: "It is sunny.", Reasoning: "The tool returned sunny."},
	})

	if convertErr != nil {
		t.Fatal(convertErr)
	}
	if len(messages) != 4 {
		t.Fatalf("converted messages = %d, want 4", len(messages))
	}

	for index, expectedReasoning := range map[int]string{1: "I need the weather tool.", 3: "The tool returned sunny."} {
		data, err := json.Marshal(messages[index])
		if err != nil {
			t.Fatal(err)
		}
		var message map[string]any
		if err := json.Unmarshal(data, &message); err != nil {
			t.Fatal(err)
		}
		if message["reasoning_content"] != expectedReasoning {
			t.Fatalf("message %d reasoning_content = %v, want %q", index, message["reasoning_content"], expectedReasoning)
		}
	}

	data, err := json.Marshal(messages[1])
	if err != nil {
		t.Fatal(err)
	}
	var toolCallMessage map[string]any
	if err := json.Unmarshal(data, &toolCallMessage); err != nil {
		t.Fatal(err)
	}
	if toolCallMessage["content"] != "Let me check." {
		t.Fatalf("tool-call content = %v, want %q", toolCallMessage["content"], "Let me check.")
	}
	if len(toolCallMessage["tool_calls"].([]any)) != 1 {
		t.Fatalf("tool_calls = %v, want one call", toolCallMessage["tool_calls"])
	}
}

func TestConvertConversationsCombinesOnlyLeadingSystemMessages(t *testing.T) {
	provider := &OpenAIBaseProvider{}
	conversations := []common.Conversation{
		{Role: common.ConversationRoleSystem, Text: "time"},
		{Role: common.ConversationRoleSystem, Text: "project"},
		{Role: common.ConversationRoleSystem, Text: "skills"},
		{Role: common.ConversationRoleSystem, Text: "tools"},
		{Role: common.ConversationRoleUser, Text: "hello"},
		{Role: common.ConversationRoleAssistant, Text: "hi"},
		{Role: common.ConversationRoleSystem, Text: "later instruction"},
	}
	messages, err := provider.convertConversations(conversations)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(messages)
	if err != nil {
		t.Fatal(err)
	}
	var got []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := []struct{ role, content string }{
		{"system", "time\n\nproject\n\nskills\n\ntools"},
		{"user", "hello"},
		{"assistant", "hi"},
		{"system", "later instruction"},
	}
	if len(got) != len(want) {
		t.Fatalf("messages = %s", data)
	}
	for i := range want {
		if got[i].Role != want[i].role || got[i].Content != want[i].content {
			t.Fatalf("message %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if conversations[0].Text != "time" || conversations[1].Text != "project" {
		t.Fatal("conversion mutated the original conversations")
	}
}

func TestChatImageAttachmentsReachProviderAsImageContent(t *testing.T) {
	directory := t.TempDir()
	previous := util.GetLocation().GetUserDataDirectory()
	util.GetLocation().UpdateUserDataDirectory(directory)
	t.Cleanup(func() { util.GetLocation().UpdateUserDataDirectory(previous) })
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "image.png")
	if err := os.WriteFile(path, encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	attachment, err := common.ImportChatAttachment(path)
	if err != nil {
		t.Fatal(err)
	}
	provider := &OpenAIBaseProvider{}
	history := []common.Conversation{{Role: common.ConversationRoleUser, Text: "Describe", Attachments: []common.AIChatAttachment{attachment}}}
	input, err := responsesInput(history)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(input)
	if err != nil || !bytes.Contains(payload, []byte(`"type":"input_image"`)) || !bytes.Contains(payload, []byte(`"image_url":"data:image/png;base64,`)) {
		t.Fatal("missing Responses image", err)
	}
	messages, err := provider.convertConversations(history)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(messages)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"type":"image_url"`) || !strings.Contains(string(data), "data:image/png;base64,") || strings.Contains(string(data), "chat-attachment:") {
		t.Fatalf("provider payload = %s", data)
	}
	legacy, err := provider.convertConversations([]common.Conversation{{Role: common.ConversationRoleUser, Text: "Describe", Images: []common.WoxImage{common.NewWoxImageAbsolutePath(path)}}})
	if err != nil {
		t.Fatal(err)
	}
	legacyJSON, _ := json.Marshal(legacy)
	if !bytes.Equal(data, legacyJSON) {
		t.Fatal("legacy Images and attachments should use the same provider content")
	}
	if err := os.Remove(common.ChatAttachmentPath(attachment)); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.convertConversations([]common.Conversation{{Role: common.ConversationRoleUser, Attachments: []common.AIChatAttachment{attachment}}}); err == nil {
		t.Fatal("missing image must fail instead of silently sending only text")
	}
}

func TestNonDeepSeekToolCallAssistantMessageOmitsContent(t *testing.T) {
	provider := NewOpenAIBaseProvider(setting.AIProvider{Name: "openai", Host: "https://api.openai.com/v1"})
	messages, err := provider.convertConversations([]common.Conversation{
		{Role: common.ConversationRoleUser, Text: "weather"},
		{Role: common.ConversationRoleAssistant, Text: "checking", Reasoning: "hidden"},
		{Role: common.ConversationRoleTool, ToolCallInfo: common.ToolCallInfo{Id: "call-1", Name: "weather", Delta: `{}`, Response: "sunny"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(messages)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 4 {
		t.Fatalf("messages = %s, want 4", data)
	}
	if _, hasContent := decoded[2]["content"]; hasContent {
		t.Fatalf("non-DeepSeek tool_call assistant message should omit content: %s", data)
	}
	if _, hasReasoning := decoded[2]["reasoning_content"]; hasReasoning {
		t.Fatalf("non-DeepSeek tool_call assistant message should omit reasoning_content: %s", data)
	}
}

func TestOpenAIStreamTextReasoningThinkTagsCommentsAndLargeLine(t *testing.T) {
	largePadding := strings.Repeat("a", 70*1024)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("path = %q, want /v1/chat/completions", r.URL.Path)
		}
		if gotUA := r.Header.Get("User-Agent"); gotUA != "Wox" {
			t.Fatalf("User-Agent = %q, want Wox", gotUA)
		}
		for headerName := range r.Header {
			if strings.HasPrefix(strings.ToLower(headerName), "x-stainless-") {
				t.Fatalf("unexpected SDK fingerprint header %q", headerName)
			}
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			": OPENROUTER PROCESSING\n\n",
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"reasoning\":\"step1 \"}}]}\n\n",
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":\"step2\"}}]}\n\n",
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"<thi\"}}]}\n\n",
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"nk>inner thought</think>\\n\\n\"}}]}\n\n",
			fmt.Sprintf("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello %s\"}}]}\n\n", largePadding),
			"data: [DONE]\n\n",
		}
		for _, c := range chunks {
			_, _ = io.WriteString(w, c)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer server.Close()

	provider := NewOpenAIBaseProvider(setting.AIProvider{Name: "openai", Host: server.URL + "/v1", ApiKey: "test-key"})
	stream, err := provider.ChatStream(context.Background(), common.Model{Name: "gpt-4o"}, []common.Conversation{
		{Role: common.ConversationRoleUser, Text: "hi"},
	}, common.EmptyChatOptions)
	if err != nil {
		t.Fatal(err)
	}

	var final common.ChatStreamData
	for {
		data, err := stream.Receive(context.Background())
		if errors.Is(err, ChatStreamNoContentErr) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if data.Status == common.ChatStreamStatusStreamed {
			final = data
			break
		}
	}

	wantReasoning := "step1 step2inner thought"
	if final.Reasoning != wantReasoning {
		t.Fatalf("Reasoning = %q, want %q", final.Reasoning, wantReasoning)
	}
	wantData := "hello " + largePadding
	if final.Data != wantData {
		t.Fatalf("Data len = %d, want %d", len(final.Data), len(wantData))
	}
}

func TestOpenAIStreamMultiToolCallsAndArgumentNormalization(t *testing.T) {
	toolName := "test_norm_tool"
	GetToolRegistry().Register(common.Tool{
		Name:   toolName,
		Source: common.ToolSourceBuiltin,
		Parameters: jsonschema.Definition{
			Type: jsonschema.Object,
			Properties: map[string]jsonschema.Definition{
				"sequence_number": {Type: jsonschema.Integer},
				"label":           {Type: jsonschema.String},
			},
			Required: []string{"sequence_number", "label"},
		},
	})
	t.Cleanup(func() { GetToolRegistry().Unregister(toolName) })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var reqMap map[string]any
		if err := json.Unmarshal(body, &reqMap); err != nil {
			t.Fatal(err)
		}
		if reqMap["tool_choice"] != "auto" {
			t.Fatalf("tool_choice = %v, want auto", reqMap["tool_choice"])
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []string{
			fmt.Sprintf(`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":%q,"arguments":"{\"sequence"}}]}}]}`, toolName) + "\n\n",
			`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"Number\":42}"}}]}}]}` + "\n\n",
			fmt.Sprintf(`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"id":"call_2","type":"function","function":{"name":%q,"arguments":"{\"sequence_number\":7,\"label\":\"ok\"}"}}]}}]}`+"\n\n", toolName),
			"data: [DONE]\n\n",
		}
		for _, c := range chunks {
			_, _ = io.WriteString(w, c)
		}
	}))
	defer server.Close()

	provider := NewOpenAIBaseProvider(setting.AIProvider{Name: "openai", Host: server.URL + "/v1", ApiKey: "k"})
	tool, _ := GetToolRegistry().Get(toolName)
	stream, err := provider.ChatStream(context.Background(), common.Model{Name: "gpt-4o"}, []common.Conversation{
		{Role: common.ConversationRoleUser, Text: "run"},
	}, common.ChatOptions{Tools: []common.Tool{tool}})
	if err != nil {
		t.Fatal(err)
	}

	var streamingToolSnapshot []common.ToolCallInfo
	var final common.ChatStreamData
	for {
		data, err := stream.Receive(context.Background())
		if errors.Is(err, ChatStreamNoContentErr) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if data.Status == common.ChatStreamStatusStreaming && len(data.ToolCalls) == 2 {
			streamingToolSnapshot = data.ToolCalls
		}
		if data.Status == common.ChatStreamStatusStreamed {
			final = data
			break
		}
	}

	if len(streamingToolSnapshot) != 2 || streamingToolSnapshot[0].Status != common.ToolCallStatusPending || streamingToolSnapshot[1].Status != common.ToolCallStatusStreaming {
		t.Fatalf("streaming tool statuses = %+v", streamingToolSnapshot)
	}
	if len(final.ToolCalls) != 2 {
		t.Fatalf("final ToolCalls = %d, want 2", len(final.ToolCalls))
	}
	if final.ToolCalls[0].Id != "call_1" || final.ToolCalls[0].Arguments["sequence_number"] != int64(42) || final.ToolCalls[0].Arguments["label"] != "" {
		t.Fatalf("normalized call 0 = %+v", final.ToolCalls[0])
	}
	if final.ToolCalls[1].Id != "call_2" || final.ToolCalls[1].Arguments["sequence_number"] != int64(7) || final.ToolCalls[1].Arguments["label"] != "ok" {
		t.Fatalf("normalized call 1 = %+v", final.ToolCalls[1])
	}
}

func TestOpenAIErrorsAndRetryPolicy(t *testing.T) {
	// Incomplete or malformed Responses streams must never dispatch a partial tool.
	for _, event := range []string{
		`{"type":"response.incomplete","response":{"incomplete_details":{"reason":"max_output_tokens"}}}`,
		`{"type":"response.failed","response":{"error":{"message":"failed"}}}`,
		`{"type":"response.completed","response":{"output":[{"type":"function_call","call_id":"call_1","name":"bad","arguments":"null"}]}}`,
		`{"type":"response.completed","response":{"output":[{"type":"function_call","call_id":"call_1","name":"bad","arguments":"{}"},{"type":"function_call","call_id":"call_1","name":"bad","arguments":"{}"}]}}`,
		`[DONE]`,
	} {
		stream := &responsesStream{stream: newSSEReader(io.NopCloser(strings.NewReader("data: " + event + "\n\n")))}
		if result, err := stream.Receive(t.Context()); err == nil || !stream.stream.closed || len(result.ToolCalls) != 0 {
			t.Fatalf("accepted failed stream %s", event)
		}
	}
	t.Run("siliconflow numeric code body preserved", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"code":20015,"message":"model does not support parameter"}`)
		}))
		defer server.Close()

		provider := NewOpenAIBaseProvider(setting.AIProvider{Name: "siliconflow", Host: server.URL + "/v1", ApiKey: "k"})
		_, err := provider.ChatStream(context.Background(), common.Model{Name: "m"}, []common.Conversation{{Role: common.ConversationRoleUser, Text: "hi"}}, common.EmptyChatOptions)
		if err == nil {
			t.Fatal("expected error")
		}
		var apiErr *ProviderAPIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 {
			t.Fatalf("unexpected error = %v", err)
		}
		if !strings.Contains(err.Error(), "20015") || !strings.Contains(err.Error(), "400") {
			t.Fatalf("error missing status or body: %s", err.Error())
		}
	})

	t.Run("401 does not retry and returns ProviderAPIError", func(t *testing.T) {
		var attempts atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"unauthorized"}`)
		}))
		defer server.Close()

		provider := NewOpenAIBaseProvider(setting.AIProvider{Name: "openai", Host: server.URL + "/v1", ApiKey: "bad"})
		err := provider.Ping(context.Background())
		var apiErr *ProviderAPIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != 401 {
			t.Fatalf("err = %v, want 401 ProviderAPIError", err)
		}
		if attempts.Load() != 1 {
			t.Fatalf("attempts = %d, want 1", attempts.Load())
		}
	})

	t.Run("429 retries online and does not retry offline", func(t *testing.T) {
		var attempts atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if attempts.Add(1) == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"m1"}]}`)
		}))
		defer server.Close()

		provider := NewOpenAIBaseProvider(setting.AIProvider{Name: "openai", Host: server.URL + "/v1", ApiKey: "k"})
		models, err := provider.Models(context.Background())
		if err != nil {
			t.Fatalf("expected retry to succeed, got %v", err)
		}
		if len(models) != 1 || models[0].Name != "m1" || attempts.Load() != 2 {
			t.Fatalf("models=%+v attempts=%d", models, attempts.Load())
		}

		wasOffline := network.Default.IsOffline()
		network.Default.SetOffline(true)
		t.Cleanup(func() { network.Default.SetOffline(wasOffline) })

		attempts.Store(0)
		offlineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer offlineServer.Close()

		offlineProvider := NewOpenAIBaseProvider(setting.AIProvider{Name: "openai", Host: offlineServer.URL + "/v1", ApiKey: "k"})
		if _, err := offlineProvider.Models(context.Background()); err == nil {
			t.Fatal("expected offline 429 to fail without retrying")
		}
		if attempts.Load() != 1 {
			t.Fatalf("offline attempts = %d, want 1", attempts.Load())
		}
	})
}

func TestOpenAICompatibleProviderSpecificOptionsAndURLJoining(t *testing.T) {
	t.Run("model-specific format probe and stateless function calls", func(t *testing.T) {
		ctx := t.Context()
		var probes, rounds atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req map[string]any
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
				return
			}
			if req["stream"] != true {
				probes.Add(1)
				if r.URL.Path == "/v1/responses" {
					fmt.Fprint(w, `{"object":"response","output":[],"status":"incomplete"}`)
				} else if r.URL.Path == "/v1/chat/completions" {
					fmt.Fprint(w, `{"choices":[{"message":{"content":"OK"}}]}`)
				} else {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				return
			}
			if r.URL.Path != "/v1/responses" || req["store"] != false || req["messages"] != nil || req["model"] != "gpt-6.3-astra" {
				t.Errorf("wrong transport: %s %v", r.URL.Path, req)
				return
			}
			input, _ := req["input"].([]any)
			w.Header().Set("Content-Type", "text/event-stream")
			switch rounds.Add(1) {
			case 1:
				if len(input) != 2 || req["max_output_tokens"] != float64(128) || req["max_completion_tokens"] != nil || req["reasoning_effort"] != nil || req["reasoning"].(map[string]any)["effort"] != "high" {
					t.Errorf("bad input: %v", req)
				}
				tool := req["tools"].([]any)[0].(map[string]any)
				if tool["name"] != "web_search" || tool["type"] != "function" || tool["strict"] != false || tool["parameters"] == nil || tool["function"] != nil {
					t.Errorf("bad tool: %v", tool)
				}
				fmt.Fprint(w, strings.Repeat("data: {\"type\":\"response.in_progress\"}\n\n", 14))
				fmt.Fprint(w, `data: {"type":"response.reasoning_summary_text.delta","output_index":0,"delta":"Checking"}

data: {"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"web_search","arguments":""}}

data: {"type":"response.function_call_arguments.delta","output_index":1,"delta":"{\"query\":"}

data: {"type":"response.function_call_arguments.delta","output_index":1,"delta":"\"Wox\"}"}

data: {"type":"response.completed","response":{"output":[{"type":"reasoning","encrypted_content":"opaque","summary":[{"type":"summary_text","text":"Checking"}]},{"type":"function_call","id":"fc_1","call_id":"call_1","name":"web_search","arguments":"{\"query\":\"Wox\"}"}]}}

`)
			case 2:
				if len(input) != 5 || input[2].(map[string]any)["encrypted_content"] != "opaque" || input[3].(map[string]any)["call_id"] != "call_1" || input[4].(map[string]any)["type"] != "function_call_output" || input[4].(map[string]any)["output"] != "found" || input[4].(map[string]any)["call_id"] != "call_1" {
					t.Errorf("bad replay: %v", input)
				}
				fmt.Fprint(w, `data: {"type":"response.output_text.delta","output_index":0,"delta":"done"}

data: {"type":"response.completed","response":{"output":[{"type":"message","content":[{"type":"output_text","text":"done"}]}]}}

`)
			default:
				t.Error("unexpected duplicate request")
			}
		}))
		defer server.Close()
		cfg := setting.AIProvider{Name: "openai", Host: server.URL + "/v1", Alias: "relay", ApiKey: "test"}
		m := common.Model{Name: "gpt-6.3-astra", Provider: cfg.Name, ProviderAlias: cfg.Alias}
		if openAIFormat(cfg, m.Name) != common.AIProtocolChatCompletions {
			t.Fatal("untested relay must keep legacy API")
		}
		p := NewOpenAIClient(ctx, cfg).(*OpenAIProvider)
		probe, err := p.ProbeFormats(ctx, m.Name)
		if err != nil || probes.Load() != 2 || probe.Preferred != common.AIProtocolResponses || probe.ChatCompletions != common.Supported {
			t.Fatal(probe, err)
		}
		other := cfg
		other.ApiKey = "other"
		if openAIFormat(other, m.Name) != common.AIProtocolChatCompletions || openAIFormat(cfg, "other") != common.AIProtocolChatCompletions {
			t.Fatal("leaked a probe across accounts or models")
		}
		opts := common.ChatOptions{Tools: []common.Tool{{Name: "web_search", InputSchema: map[string]any{"type": "object"}}}, ReasoningEffort: "high", ExtraBody: `{"max_completion_tokens":128}`}
		history := []common.Conversation{{Role: common.ConversationRoleSystem, Text: "test"}, {Role: common.ConversationRoleUser, Text: "search"}}
		for i := 0; i < 2; i++ {
			stream, err := p.ChatStream(ctx, m, history, opts)
			if err != nil {
				t.Fatal(err)
			}
			for {
				result, err := stream.Receive(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if result.Status != common.ChatStreamStatusStreamed {
					continue
				}
				if i == 0 {
					if result.Reasoning != "Checking" || len(result.ToolCalls) != 1 || result.ToolCalls[0].Arguments["query"] != "Wox" {
						t.Fatalf("bad result %+v", result)
					}
					call := result.ToolCalls[0]
					call.Response = "found"
					history = append(history, common.Conversation{Role: common.ConversationRoleAssistant, ProviderOutput: result.ProviderOutput}, common.Conversation{Role: common.ConversationRoleTool, ToolCallInfo: call})
					if b, _ := json.Marshal(history); bytes.Contains(b, []byte("opaque")) {
						t.Fatal("provider replay persisted")
					}
				} else if result.Data != "done" || len(result.ToolCalls) != 0 {
					t.Fatal(result)
				}
				break
			}
		}
		cfg.APIFormat = common.AIProtocolChatCompletions
		probe, err = NewOpenAIClient(ctx, cfg).(*OpenAIProvider).ProbeFormats(ctx, m.Name)
		if err != nil || probes.Load() != 3 || probe.Preferred != cfg.APIFormat || openAIFormat(cfg, m.Name) != cfg.APIFormat {
			t.Fatal("pinned protocol ignored", err)
		}
	})

	t.Run("per-command JSON and reserved request fields", func(t *testing.T) {
		ctx := t.Context()
		model := common.Model{Name: "model", Provider: "openai"}
		for _, raw := range []string{`{"input":[]}`, `{"store":true}`, `{"previous_response_id":"remote"}`, `{"max_tokens":32,"max_output_tokens":32}`, `{"reasoning":{"effort":"low"}}`, `{"reasoning_effort":"low"}`} {
			if ValidateChatParameters(ctx, model, common.ChatOptions{ReasoningEffort: "high", ExtraBody: raw}) == nil {
				t.Fatalf("allowed Responses conflict %s", raw)
			}
		}
		p := NewOpenAIBaseProvider(setting.AIProvider{Name: model.Provider})
		opts := common.ChatOptions{ExtraBody: `{"temperature":0,"seed":9007199254740993,"thinking":{"type":"enabled"},"flag":false,"stop":["x",null],"reasoning_effort":"future"}`}
		body, err := p.buildChatRequestBody(ctx, model, nil, nil, nil, opts, true)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]json.RawMessage
		if json.Unmarshal(encoded, &got) != nil || json.Unmarshal([]byte(opts.ExtraBody), &want) != nil {
			t.Fatal("invalid request")
		}
		if len(got) != len(want)+3 || string(got["stream"]) != "true" {
			t.Fatalf("request parameters not at top level: %s", encoded)
		}
		for key, v := range want {
			if !bytes.Equal(got[key], v) {
				t.Fatalf("%s changed: %s", key, got[key])
			}
		}
		for _, raw := range []string{"", "  ", "{}"} {
			clean, err := p.buildChatRequestBody(ctx, model, nil, nil, nil, common.ChatOptions{ExtraBody: raw}, true)
			if err != nil || len(clean) != 3 {
				t.Fatalf("default command inherited options: %v, %v", clean, err)
			}
		}
		for _, raw := range []string{"null", "[]", "42", "{", `{}{}`, `{"model":""}`, `{"messages":[]}`, `{"stream":false}`, `{"tools":[]}`, `{"tool_choice":"auto"}`} {
			bad := common.ChatOptions{ExtraBody: raw}
			if ValidateChatParameters(ctx, model, bad) == nil {
				t.Fatalf("accepted %s on save", raw)
			}
			if _, err := p.buildChatRequestBody(ctx, model, nil, nil, nil, bad, true); err == nil {
				t.Fatalf("accepted %s at runtime", raw)
			}
		}
	})

	t.Run("google trailing slash host", func(t *testing.T) {
		p := NewGoogleProvider(context.Background(), setting.AIProvider{Name: "google", Host: "https://generativelanguage.googleapis.com/v1beta/openai/"}).(*GoogleProvider)
		got, err := p.buildEndpointURL("chat/completions", nil)
		if err != nil {
			t.Fatal(err)
		}
		want := "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
		if got != want {
			t.Fatalf("url = %q, want %q", got, want)
		}
	})

	t.Run("deepseek thinking extra body", func(t *testing.T) {
		var captured map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/models" {
				_, _ = io.WriteString(w, `{"data":[{"id":"deepseek-chat","effort":{"supported_levels":["high","future"],"default_level":"high"}},{"id":"legacy","effort":false}]}`)
				return
			}
			_ = json.NewDecoder(r.Body).Decode(&captured)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		}))
		defer server.Close()

		p := NewDeepSeekProvider(context.Background(), setting.AIProvider{Name: "deepseek", Host: server.URL, ApiKey: "k"})
		models, err := p.Models(t.Context())
		if err != nil || len(models) != 2 || !slices.Equal(models[0].ReasoningEfforts, []string{"high", "future"}) || models[0].DefaultReasoningEffort != "high" || len(models[1].ReasoningEfforts) > 0 {
			t.Fatalf("deepseek catalog = %+v, %v", models, err)
		}
		opts := common.ChatOptions{ThinkingMode: common.ChatThinkingModeThinking, ReasoningEffort: models[0].ReasoningEfforts[1], ExtraBody: `{"max_tokens":512}`}
		stream, err := p.ChatStream(t.Context(), models[0].Model, []common.Conversation{{Role: common.ConversationRoleUser, Text: "hi"}}, opts)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = stream.Receive(context.Background())
		thinking, _ := captured["thinking"].(map[string]any)
		if thinking["type"] != "enabled" || captured["reasoning_effort"] != "future" || captured["max_tokens"] != float64(512) {
			t.Fatalf("deepseek payload = %v", captured)
		}
		for _, raw := range []string{`{"thinking":{}}`, `{"reasoning_effort":"other"}`} {
			opts.ExtraBody = raw
			if ValidateChatParameters(t.Context(), models[0].Model, opts) == nil {
				t.Fatalf("accepted conflicting field %s", raw)
			}
			if _, err := p.ChatStream(t.Context(), models[0].Model, nil, opts); err == nil {
				t.Fatalf("sent conflicting field %s", raw)
			}
		}
	})

	t.Run("openrouter headers and siliconflow sub_type + enable_thinking", func(t *testing.T) {
		var sawReferer, sawTitle, sawSubType string
		var captured map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/models":
				sawSubType = r.URL.Query().Get("sub_type")
				sawReferer = r.Header.Get("HTTP-Referer")
				sawTitle = r.Header.Get("X-Title")
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"data":[{"id":"qwen","reasoning":{"supported_efforts":["medium","low"],"default_effort":"low"}}]}`)
			case "/chat/completions":
				_ = json.NewDecoder(r.Body).Decode(&captured)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: [DONE]\n\n")
			}
		}))
		defer server.Close()

		or := NewOpenRouterProvider(context.Background(), setting.AIProvider{Name: "openrouter", Host: server.URL, ApiKey: "k"})
		models, err := or.Models(t.Context())
		if err != nil || len(models) != 1 || !slices.Equal(models[0].ReasoningEfforts, []string{"medium", "low"}) || models[0].DefaultReasoningEffort != "low" {
			t.Fatalf("openrouter catalog = %+v, %v", models, err)
		}
		routerStream, err := or.ChatStream(t.Context(), models[0].Model, nil, common.ChatOptions{ReasoningEffort: "medium"})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = routerStream.Receive(t.Context())
		reasoning, _ := captured["reasoning"].(map[string]any)
		if reasoning["effort"] != "medium" || captured["reasoning_effort"] != nil {
			t.Fatalf("openrouter payload = %v", captured)
		}
		captured = nil
		if sawReferer != "https://github.com/Wox-launcher/Wox" || sawTitle != "Wox" {
			t.Fatalf("openrouter headers referer=%q title=%q", sawReferer, sawTitle)
		}

		sf := NewSiliconFlowProvider(context.Background(), setting.AIProvider{Name: "siliconflow", Host: server.URL, ApiKey: "k"})
		if _, err := sf.Models(context.Background()); err != nil {
			t.Fatal(err)
		}
		if sawSubType != "chat" {
			t.Fatalf("siliconflow sub_type = %q, want chat", sawSubType)
		}
		stream, err := sf.ChatStream(context.Background(), common.Model{Name: "Qwen/Qwen3-8B"}, []common.Conversation{{Role: common.ConversationRoleUser, Text: "hi"}}, common.ChatOptions{ThinkingMode: common.ChatThinkingModeNonThinking})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = stream.Receive(context.Background())
		if captured["enable_thinking"] != false {
			t.Fatalf("enable_thinking = %v, want false", captured["enable_thinking"])
		}
	})

	t.Run("minimax ping and reasoning_split", func(t *testing.T) {
		var pingPayload, chatPayload map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["stream"] == true {
				chatPayload = body
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: [DONE]\n\n")
				return
			}
			pingPayload = body
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"ok","choices":[]}`)
		}))
		defer server.Close()

		mm := NewMiniMaxProvider(context.Background(), setting.AIProvider{Name: "minimax", Host: server.URL, ApiKey: "k"})
		if err := mm.Ping(context.Background()); err != nil {
			t.Fatal(err)
		}
		if pingPayload["model"] != miniMaxModels[0] || pingPayload["max_completion_tokens"] != float64(1) {
			t.Fatalf("minimax ping payload = %+v", pingPayload)
		}
		stream, err := mm.ChatStream(context.Background(), common.Model{Name: miniMaxModels[0]}, []common.Conversation{{Role: common.ConversationRoleUser, Text: "hi"}}, common.EmptyChatOptions)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = stream.Receive(context.Background())
		if chatPayload["reasoning_split"] != true {
			t.Fatalf("minimax reasoning_split = %v, want true", chatPayload["reasoning_split"])
		}
	})
}

// Invalid model output should retain a diagnostic category without echoing tool arguments.
func TestFailedToolArgumentLogsExcludeContent(t *testing.T) {
	ctx := context.Background()
	logger := util.GetLogger()
	logger.Info(ctx, "begin tool argument diagnostics test")
	f, err := os.Open(logger.CurrentLogPath())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		t.Fatal(err)
	}
	const marker = "synthetic-private-tool-argument"
	stream := OpenAIBaseProviderStream{stream: newSSEReader(io.NopCloser(strings.NewReader(""))), toolCalls: []openAIAccumulatedToolCall{{Arguments: marker}}}
	result, err := stream.Receive(ctx)
	if err != nil || len(result.ToolCalls) != 1 || result.ToolCalls[0].Status != common.ToolCallStatusFailed {
		t.Fatalf("expected malformed tool argument failure: %v", err)
	}
	data, err := io.ReadAll(f)
	if err != nil || bytes.Contains(data, []byte(marker)) || !bytes.Contains(data, []byte("Failed to unmarshal tool call arguments")) {
		t.Fatalf("missing or unsafe tool argument diagnostic: %v", err)
	}
}
