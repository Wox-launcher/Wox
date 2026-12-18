package common

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"wox/common/jsonschema"
)

type ConversationRole string
type ProviderName string

// AIProtocol is a per-connection preference. Existing settings omit it and use Auto.
type AIProtocol string

const (
	AIProtocolAuto            AIProtocol = ""
	AIProtocolResponses       AIProtocol = "responses"
	AIProtocolChatCompletions AIProtocol = "chat-completions"
)

const ProviderNameLMStudio ProviderName = "lmstudio"
const ProviderNameRapidMLX ProviderName = "rapid-mlx"

// IsInstalledCLI identifies providers that reuse a locally authenticated command.
func (p ProviderName) IsInstalledCLI() bool {
	switch p {
	case "antigravity-cli", "claude-cli", "codex-cli", "opencode-cli", "grok-cli":
		return true
	}
	return false
}

// SupportsThinkingMode identifies adapters with a separate on/off request field.
// A list of effort levels alone does not imply that reasoning can be disabled.
func (p ProviderName) SupportsThinkingMode() bool {
	return p == "deepseek" || p == "siliconflow"
}

type ChatStreamDataStatus string
type ChatThinkingMode string

type AIChatMCPServerType string

const (
	AIChatMCPServerTypeSTDIO          AIChatMCPServerType = "stdio"
	AIChatMCPServerTypeStreamableHTTP AIChatMCPServerType = "streamable-http"
)

const (
	ChatThinkingModeProviderDefault ChatThinkingMode = "provider_default"
	ChatThinkingModeThinking        ChatThinkingMode = "thinking"
	ChatThinkingModeNonThinking     ChatThinkingMode = "non_thinking"
)

var (
	ConversationRoleSystem    ConversationRole = "system"
	ConversationRoleUser      ConversationRole = "user"
	ConversationRoleAssistant ConversationRole = "assistant"
	ConversationRoleTool      ConversationRole = "tool"
)

const (
	ChatStreamStatusStreaming       ChatStreamDataStatus = "streaming"         // steaming data or tool call
	ChatStreamStatusStreamed        ChatStreamDataStatus = "streamed"          // all data and tool call streamed, if there is any tool call, it will be running_tool_call next, otherwise finished
	ChatStreamStatusRunningToolCall ChatStreamDataStatus = "running_tool_call" // running all tool calls, after all tool call finished, it will be finished
	ChatStreamStatusFinished        ChatStreamDataStatus = "finished"          // all data and tool call(if any) finished
	ChatStreamStatusError           ChatStreamDataStatus = "error"             // error occurred between sreaming or tool call
)

const (
	ToolCallStatusStreaming ToolCallStatus = "streaming" // tool call is streaming, after streaming finished, tool call will be pending to be running
	ToolCallStatusPending   ToolCallStatus = "pending"   // streaming finished, ready to run
	ToolCallStatusRunning   ToolCallStatus = "running"
	ToolCallStatusSucceeded ToolCallStatus = "succeeded"
	ToolCallStatusFailed    ToolCallStatus = "failed"
)

type ChatStreamFunc func(result ChatStreamData)

type ChatStreamData struct {
	ProviderOutput []json.RawMessage `json:"-"`
	Status         ChatStreamDataStatus
	// Aggregated data, E.g. Data is streamed by 3 chunks, then Data1 = chunk1, Data2 = chunk1 + chunk2, Data3 = chunk1 + chunk2 + chunk3
	Data string
	// Reasoning content from models that support reasoning (e.g., DeepSeek, OpenAI o1). Separate from Data for clean processing.
	Reasoning string
	ToolCalls []ToolCallInfo
	// Conversations preserves interleaved assistant/tool output from agent providers.
	// When absent, consumers use the legacy aggregated fields above.
	Conversations []Conversation
	// IterationLimitReached identifies a terminal limit error for internal chat consumers.
	IterationLimitReached bool `json:"-"`
}

func (c *ChatStreamData) IsNotFinished() bool {
	return c.Status == ChatStreamStatusStreaming || c.Status == ChatStreamStatusStreamed || c.Status == ChatStreamStatusRunningToolCall
}

func (c *ChatStreamData) IsAllToolCallsSucceeded() bool {
	if c.Status != ChatStreamStatusFinished {
		return false
	}
	if len(c.ToolCalls) == 0 {
		return false
	}

	for _, toolCall := range c.ToolCalls {
		if toolCall.Status != ToolCallStatusSucceeded {
			return false
		}
	}

	return true
}

func (c *ChatStreamData) ToMarkdown() string {
	content := c.Data
	thinking := c.Reasoning

	if thinking == "" {
		return content
	}

	// everyline in thinking should be prefixed with "> "
	thinkingLines := strings.Split(thinking, "\n")
	for i, line := range thinkingLines {
		thinkingLines[i] = "> " + line
	}
	thinking = strings.Join(thinkingLines, "\n")

	return thinking + "\n\n" + content
}

type ToolCallInfo struct {
	Id        string
	Name      string
	Source    ToolSource
	Server    string
	Arguments map[string]any
	Status    ToolCallStatus

	Delta          string // when toolcall is streaming, we will put the delta content here
	Response       string
	StartTimestamp int64
	EndTimestamp   int64
}

// OriginLabel returns a source-qualified tool name for UI and logs.
// MCP tools use "server/name"; builtin tools use "builtin/name".
func (t ToolCallInfo) OriginLabel() string {
	return FormatToolOrigin(t.Source, t.Server, t.Name)
}

// FormatToolOrigin qualifies a tool name with builtin or MCP server identity.
func FormatToolOrigin(source ToolSource, server, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	switch source {
	case ToolSourceMCP:
		if server = strings.TrimSpace(server); server != "" {
			return server + "/" + name
		}
		return string(ToolSourceMCP) + "/" + name
	case ToolSourceBuiltin:
		return string(ToolSourceBuiltin) + "/" + name
	case ToolSourcePlugin:
		if server = strings.TrimSpace(server); server != "" {
			return string(ToolSourcePlugin) + "/" + server + "/" + name
		}
		return string(ToolSourcePlugin) + "/" + name
	default:
		return name
	}
}

type ToolCallStatus string

// AISkillRef is the stable message-level pointer to a local SKILL.md bundle.
type AISkillRef struct {
	Id     string
	Name   string
	Path   string
	Source string
}

// AIMentionKind identifies one @mention family in AI Chat. Plugins are the first kind.
// To add another family: define a kind, register it in IsAIMentionKind, supply a catalog
// source, choose the {kind:payload} tag body, and handle that kind at runtime.
type AIMentionKind string

const (
	AIMentionKindPlugin AIMentionKind = "plugin"
)

// IsAIMentionKind reports whether kind is a chat @mention family. {skill:...} is not.
func IsAIMentionKind(kind string) bool {
	switch AIMentionKind(kind) {
	case AIMentionKindPlugin:
		return true
	default:
		return false
	}
}

// AIMentionRef is the stable message-level pointer to one @mention.
type AIMentionRef struct {
	Kind AIMentionKind
	Id   string
	Name string
}

// AIPluginMention is one plugin the chat composer can @mention.
type AIPluginMention struct {
	Id     string
	Name   string
	NameEn string
	Icon   WoxImage
}

// AIChatAttachment preserves user-provided material separately from instructions.
// URL holds a managed image reference or an original file path; quotes keep their Text.
type AIChatAttachment struct {
	ID       string
	Kind     string
	Name     string `json:",omitempty"`
	Text     string `json:",omitempty"`
	MimeType string `json:",omitempty"`
	URL      string `json:",omitempty"`
}

const (
	AIChatAttachmentQuote  = "quote"
	AIChatAttachmentImage  = "image"
	AIChatAttachmentFile   = "file"
	AIChatAttachmentFolder = "folder"
)

type Conversation struct {
	// ProviderOutput carries opaque items between tool rounds only. They must
	// never be persisted, forwarded over IPC or replayed to a different provider.
	ProviderOutput []json.RawMessage `json:"-"`
	Id             string
	Role           ConversationRole
	Text           string
	Reasoning      string             // Reasoning content from models that support reasoning (e.g., DeepSeek, OpenAI o1, qwen3)
	Attachments    []AIChatAttachment `json:",omitempty"`
	Images         []WoxImage
	SkillRefs      []AISkillRef
	Mentions       []AIMentionRef
	ToolCallInfo   ToolCallInfo
	Timestamp      int64
}

type AIProviderInfo struct {
	Name        ProviderName
	Icon        WoxImage
	DefaultHost string
}

// Capability leaves unreported features unknown for custom and offline providers.
type Capability uint8

const (
	UnknownCapability Capability = iota
	Supported
	Unsupported
)

func Supports(value bool) Capability {
	if value {
		return Supported
	}
	return Unsupported
}

// ModelCapabilities describes the current transport, never the saved model identity.
type ModelCapabilities struct {
	DisplayName                                    string
	Deprecated                                     bool
	Chat, Images, Tools, Reasoning, ThinkingToggle Capability
	ContextLimit, InputLimit, OutputLimit          int
}

// ChatReasoning applies only to main turns in this conversation.
type ChatReasoning struct {
	ThinkingMode    ChatThinkingMode `json:",omitempty"`
	ReasoningEffort string           `json:",omitempty"`
}

type Model struct {
	Name          string
	Provider      ProviderName
	ProviderAlias string // optional, used to choose the correct provider config when there are multiple
}

func (m *Model) ProviderName() string {
	if m.ProviderAlias != "" {
		return m.ProviderAlias
	}

	return string(m.Provider)
}

type AIChatData struct {
	ChatReasoning
	ContextTokens     int `json:",omitempty"`
	Id                string
	ProjectId         string `json:",omitempty"`
	Title             string
	Conversations     []Conversation
	CompactionEntries []AIChatCompactionEntry
	Model             Model
	DebugTrace        *AIChatDebugTrace

	CreatedAt int64
	UpdatedAt int64

	// IsStreaming is a transient UI-only flag; never persisted.
	IsStreaming bool

	// IsSummary marks preview sidebar entries that omit full conversations and
	// must be loaded on demand before opening.
	IsSummary bool
}

// AIChatCompactionEntry records a runtime context checkpoint for long chats.
// Persisted conversations remain complete; runtime requests use the latest
// entry summary plus conversations starting from FirstKeptConversationId.
type AIChatCompactionEntry struct {
	Id                           string
	Summary                      string
	FirstCompactedConversationId string
	LastCompactedConversationId  string
	FirstKeptConversationId      string
	EstimatedTokensBefore        int
	EstimatedTokensAfter         int
	ConversationCount            int
	Model                        Model
	CreatedAt                    int64
}

type AIChatDebugEventType string

const (
	AIChatDebugEventModelCallStarted  AIChatDebugEventType = "model_call_started"
	AIChatDebugEventModelCallFinished AIChatDebugEventType = "model_call_finished"
	AIChatDebugEventModelCallError    AIChatDebugEventType = "model_call_error"
	AIChatDebugEventToolCallStarted   AIChatDebugEventType = "tool_call_started"
	AIChatDebugEventToolCallFinished  AIChatDebugEventType = "tool_call_finished"
)

// AIChatDebugTrace is a development-only timeline of the runtime chat loop.
// It records the exact request/response boundaries and must not be persisted.
type AIChatDebugTrace struct {
	Events                   []AIChatDebugEvent
	EstimatedPersistedTokens int
	EstimatedRuntimeTokens   int

	mu      sync.Mutex
	nextSeq int
}

// AIChatDebugEvent is one timestamped request, response, error, or tool step in
// the runtime timeline.
type AIChatDebugEvent struct {
	Seq          int
	Timestamp    int64
	Type         AIChatDebugEventType
	Name         string
	Iteration    int
	CallId       string
	ParentCallId string
	Model        Model
	Status       string
	Error        string
	Request      []Conversation
	Response     []Conversation
	VisibleTools []AIChatDebugTool
	ToolCallInfo *ToolCallInfo
}

// AIChatDebugTool is the serializable subset of a runtime tool definition.
type AIChatDebugTool struct {
	Name        string
	Description string
	Source      ToolSource
	Server      string
}

// AppendEvent adds a timeline event with a monotonic sequence number.
func (t *AIChatDebugTrace) AppendEvent(event AIChatDebugEvent) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.nextSeq++
	event.Seq = t.nextSeq
	if event.Timestamp == 0 {
		event.Timestamp = time.Now().UnixMilli()
	}
	t.Events = append(t.Events, cloneAIChatDebugEvent(event))
}

// SetTokenEstimates updates the top-level token summary shown by the inspector.
func (t *AIChatDebugTrace) SetTokenEstimates(persistedTokens int, runtimeTokens int) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.EstimatedPersistedTokens = persistedTokens
	t.EstimatedRuntimeTokens = runtimeTokens
}

// SetEstimatedPersistedTokens updates the persisted-token estimate during streaming.
func (t *AIChatDebugTrace) SetEstimatedPersistedTokens(persistedTokens int) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.EstimatedPersistedTokens = persistedTokens
}

// Snapshot returns a detached copy that can be sent to UI safely.
func (t *AIChatDebugTrace) Snapshot() AIChatDebugTrace {
	if t == nil {
		return AIChatDebugTrace{}
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	return AIChatDebugTrace{
		Events:                   cloneAIChatDebugEvents(t.Events),
		EstimatedPersistedTokens: t.EstimatedPersistedTokens,
		EstimatedRuntimeTokens:   t.EstimatedRuntimeTokens,
		nextSeq:                  t.nextSeq,
	}
}

// cloneAIChatDebugEvents copies events before they leave the locked trace.
func cloneAIChatDebugEvents(events []AIChatDebugEvent) []AIChatDebugEvent {
	cloned := make([]AIChatDebugEvent, len(events))
	for i, event := range events {
		cloned[i] = cloneAIChatDebugEvent(event)
	}
	return cloned
}

// cloneAIChatDebugEvent copies nested event payloads that can be mutated while streaming.
func cloneAIChatDebugEvent(event AIChatDebugEvent) AIChatDebugEvent {
	cloned := event
	cloned.Request = cloneDebugConversations(event.Request)
	cloned.Response = cloneDebugConversations(event.Response)
	cloned.VisibleTools = append([]AIChatDebugTool(nil), event.VisibleTools...)
	if event.ToolCallInfo != nil {
		toolCallInfo := cloneDebugToolCallInfo(*event.ToolCallInfo)
		cloned.ToolCallInfo = &toolCallInfo
	}
	return cloned
}

// cloneDebugConversations copies conversation payloads stored inside trace events.
func cloneDebugConversations(conversations []Conversation) []Conversation {
	cloned := make([]Conversation, len(conversations))
	for i, conversation := range conversations {
		cloned[i] = conversation
		cloned[i].Attachments = append([]AIChatAttachment(nil), conversation.Attachments...)
		cloned[i].Images = append([]WoxImage(nil), conversation.Images...)
		cloned[i].SkillRefs = append([]AISkillRef(nil), conversation.SkillRefs...)
		cloned[i].Mentions = append([]AIMentionRef(nil), conversation.Mentions...)
		cloned[i].ToolCallInfo = cloneDebugToolCallInfo(conversation.ToolCallInfo)
	}
	return cloned
}

// cloneDebugToolCallInfo copies tool arguments so later updates do not affect older events.
func cloneDebugToolCallInfo(toolCallInfo ToolCallInfo) ToolCallInfo {
	cloned := toolCallInfo
	if toolCallInfo.Arguments != nil {
		cloned.Arguments = map[string]any{}
		for key, value := range toolCallInfo.Arguments {
			cloned.Arguments[key] = value
		}
	}
	return cloned
}

// AIChatPreviewData bootstraps the chat preview app with an active draft and lightweight saved chat summaries.
type AIChatPreviewData struct {
	ActiveChat   AIChatData
	ActiveChatId string
	Chats        []AIChatData
	SidebarOpen  bool
	// InitialAttachments seeds the composer without adding a conversation.
	InitialAttachments []AIChatAttachment `json:",omitempty"`
}

// AIChatSidebarSettings is an internal capability for the shared chat sidebar preference.
type AIChatSidebarSettings interface {
	SetChatSidebarOpen(context.Context, bool) error
}

type AIChater interface {
	Chat(ctx context.Context, aiChatData AIChatData, chatLoopCount int)
	GetChat(ctx context.Context, chatId string) (AIChatData, bool)
	StopChat(ctx context.Context, chatId string) bool
	DeleteChat(ctx context.Context, chatId string) bool
	SummarizeChat(ctx context.Context, chatId string) bool
	GetAllTools(ctx context.Context) []MCPTool
	GetAllSkills(ctx context.Context) []Skill
	ListMentionablePlugins(ctx context.Context) []AIPluginMention
	ReloadMCPServers(ctx context.Context, notifyUI bool)
	ReloadSkills(ctx context.Context) error
	GetDefaultModel(ctx context.Context) Model
	SetDefaultModel(ctx context.Context, model Model)
	// EnsureDefaultModelValid clears or rewrites persisted default_model when its provider was removed.
	EnsureDefaultModelValid(ctx context.Context)
}

var EmptyChatOptions = ChatOptions{}

type ChatOptions struct {
	Tools        []Tool
	ThinkingMode ChatThinkingMode
	// Per-command overrides stay within core. Raw request fields are never accepted from the plugin wire.
	ReasoningEffort string `json:"-"`
	ExtraBody       string `json:"-"`
	LoopPolicy      LoopPolicy
	DebugTrace      *AIChatDebugTrace
	DebugTraceName  string
	// ExecuteTool is installed by the core chat loop for agent transports. It never crosses the SDK wire.
	ExecuteTool func(context.Context, AgentToolExecutionOption) AgentToolExecutionResult `json:"-"`
}

// AgentToolExecutionOption routes an installed agent's tool call through Wox's normal executor.
type AgentToolExecutionOption struct {
	Tool     Tool
	Call     ToolCallInfo
	OnUpdate func(ToolCallInfo)
}

type AgentToolExecutionResult struct {
	Result ToolResult
	Call   ToolCallInfo
}

type MCPTool struct {
	Name        string
	Description string
	Parameters  jsonschema.Definition
	Callback    func(ctx context.Context, args map[string]any) (Conversation, error)

	ServerConfig *AIChatMCPServerConfig
}

func (t *MCPTool) Key() string {
	return fmt.Sprintf("%s:%s", t.ServerConfig.Name, t.Name)
}

// ToolSource identifies where a tool was registered.
type ToolSource string

const (
	ToolSourceMCP     ToolSource = "mcp"
	ToolSourceBuiltin ToolSource = "builtin"
	ToolSourcePlugin  ToolSource = "plugin"
)

// Tool is the unified representation that the AI consumes for any callable tool.
// MCPTool is kept for backward compatibility; MCP tools are wrapped into Tool
// at the registry layer. Builtin tools use this type directly.
type Tool struct {
	Name        string
	Description string
	Parameters  jsonschema.Definition
	// InputSchema preserves complete plugin schemas; when nil, providers use Parameters.
	InputSchema  map[string]any
	Callback     func(ctx context.Context, args map[string]any) (ToolResult, error)
	Source       ToolSource
	ServerConfig *AIChatMCPServerConfig // nil for builtin and plugin tools
	PluginId     string                 // owning plugin for ToolSourcePlugin
	PluginName   string                 // display name for ToolSourcePlugin origin labels
}

// ToolResult replaces the legacy (Conversation, error) tool callback return.
// Tools return plain text (and optional images); callers wrap this into a
// Conversation when needed.
type ToolResult struct {
	Text   string
	Images []WoxImage
}

// AIQuestionOption describes one selectable answer for the ask_user tool.
// Value is returned to the model; Title/SubTitle are UI presentation hints.
type AIQuestionOption struct {
	Value       string
	Title       string
	SubTitle    string
	Recommended bool
	Extra       map[string]string
}

// ToTool bridges an MCPTool into the unified Tool type. The MCP callback's
// Conversation result is unwrapped into ToolResult so callers can use a single
// callback shape regardless of tool source.
func (m *MCPTool) ToTool() Tool {
	return Tool{
		Name:        m.Name,
		Description: m.Description,
		Parameters:  m.Parameters,
		Callback: func(ctx context.Context, args map[string]any) (ToolResult, error) {
			conv, err := m.Callback(ctx, args)
			if err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Text: conv.Text, Images: conv.Images}, nil
		},
		Source:       ToolSourceMCP,
		ServerConfig: m.ServerConfig,
	}
}

// LoopPolicy controls the tool-enabled chat loop in AIChatStream.
type LoopPolicy struct {
	MaxIterations  int           // 0 means default (25); -1 means unlimited
	RetryOnFailure bool          // when true, tool errors are fed back to the model instead of aborting
	MaxRetries     int           // per-iteration retry cap for a single failing tool call; 0 means default (3)
	Timeout        time.Duration // 0 means no per-loop timeout
}

// Skill describes a discovered SKILL.md bundle that a model can reference.
type Skill struct {
	Id                     string
	Name                   string
	Description            string
	Path                   string
	ManifestPath           string
	Source                 string
	SourceName             string
	SourceUrl              string
	Builtin                bool
	ReadOnly               bool
	Error                  string
	Enabled                bool
	DisableModelInvocation bool

	// Deprecated: legacy manually configured skills used inline instructions.
	// Keep these fields for settings compatibility while discovered skills
	// become the runtime source of truth.
	Instructions string
	Tools        []string
	Templates    map[string]string
	Icon         WoxImage
}

// AIConfigurableBuiltinTool is one built-in tool the settings page can toggle.
type AIConfigurableBuiltinTool struct {
	Name        string
	Description string
}

// AIChatMCPServerAuth is the Cursor-style static OAuth client for a remote MCP server.
type AIChatMCPServerAuth struct {
	ClientID     string   `json:"CLIENT_ID,omitempty"`
	ClientSecret string   `json:"CLIENT_SECRET,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
}

// AIChatMCPServerConfig is the settings projection of one mcpServers JSON entry.
type AIChatMCPServerConfig struct {
	Name     string
	Type     AIChatMCPServerType
	Disabled bool

	// STDIO process
	Command              string
	Args                 []string `json:",omitempty"`
	WorkingDirectory     string   `json:",omitempty"`
	EnvironmentVariables []string // key=value
	EnvFile              string   `json:",omitempty"`
	EnvVars              []string `json:",omitempty"`

	// Streamable HTTP
	Url               string               `json:",omitempty"`
	Headers           map[string]string    `json:",omitempty"`
	HeadersHelper     string               `json:",omitempty"`
	BearerTokenEnvVar string               `json:",omitempty"`
	Auth              *AIChatMCPServerAuth `json:",omitempty"`

	// Optional tool filter applied after the server advertises its tools.
	EnabledTools  []string `json:",omitempty"`
	DisabledTools []string `json:",omitempty"`

	StartupTimeoutSec float64 `json:",omitempty"`
	ToolTimeoutSec    float64 `json:",omitempty"`
}

// ChatMessageText exports references as plain text while leaving stored user instructions intact.
func ChatMessageText(text string, attachments []AIChatAttachment) string {
	var builder strings.Builder
	for _, attachment := range attachments {
		if attachment.Kind == AIChatAttachmentFile {
			fmt.Fprintf(&builder, "Attached file: %s\nPath: %s\n\n", attachment.Name, attachment.URL)
			continue
		}
		if attachment.Kind == AIChatAttachmentFolder {
			fmt.Fprintf(&builder, "Attached folder: %s\nPath: %s\n\n", attachment.Name, attachment.URL)
			continue
		}
		if attachment.Kind == AIChatAttachmentImage {
			fmt.Fprintf(&builder, "Attached image: %s\n\n", attachment.Name)
			continue
		}
		if attachment.Kind != AIChatAttachmentQuote {
			continue
		}
		builder.WriteString("Quoted reference:\n")
		for _, line := range strings.Split(attachment.Text, "\n") {
			builder.WriteString("> ")
			builder.WriteString(line)
			builder.WriteByte('\n')
		}
		builder.WriteByte('\n')
	}
	builder.WriteString(text)
	return strings.TrimSpace(builder.String())
}
