package system

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"
	"wox/common"
	"wox/plugin"
	"wox/plugin/plugintest"
	"wox/util/overlay/textoverlay"
	"wox/util/selection"

	"github.com/stretchr/testify/require"
)

type aiCommandTestAPI struct {
	plugintest.StubAPI

	settings map[string]string

	mu           sync.Mutex
	streamCalls  int
	lastOptions  common.ChatOptions
	streamDone   chan struct{}
	streamEvents []common.ChatStreamData
	notifyCh     chan string
	beforeStream func()
	pasteOptions chan plugin.PasteOption
}

func newAICommandTestAPI(t *testing.T, commands []map[string]any) *aiCommandTestAPI {
	t.Helper()

	commandJSON, err := json.Marshal(commands)
	require.NoError(t, err)

	return &aiCommandTestAPI{
		settings:   map[string]string{"commands": string(commandJSON)},
		streamDone: make(chan struct{}, 1),
		notifyCh:   make(chan string, 10),
	}
}

func (a *aiCommandTestAPI) Notify(ctx context.Context, description string) {
	select {
	case a.notifyCh <- description:
	default:
	}
}

func (a *aiCommandTestAPI) GetTranslation(ctx context.Context, key string) string { return key }
func (a *aiCommandTestAPI) Paste(_ context.Context, option plugin.PasteOption) plugin.PasteResult {
	if a.pasteOptions != nil {
		a.pasteOptions <- option
	}
	return plugin.PasteResult{Success: true}
}

func (a *aiCommandTestAPI) GetSetting(ctx context.Context, key string) string { return a.settings[key] }
func (a *aiCommandTestAPI) SaveSetting(ctx context.Context, key string, value string, isPlatformSpecific bool) {
	a.settings[key] = value
}
func (a *aiCommandTestAPI) SetSetting(ctx context.Context, option plugin.SetSettingOption) plugin.SetSettingResult {
	a.settings[option.Key] = option.Value
	return plugin.SetSettingResult{Success: true}
}

func (a *aiCommandTestAPI) AIChatStream(ctx context.Context, model common.Model, conversations []common.Conversation, options common.ChatOptions, callback common.ChatStreamFunc) error {
	if a.beforeStream != nil {
		a.beforeStream()
	}

	a.mu.Lock()
	a.streamCalls++
	a.lastOptions = options
	a.mu.Unlock()

	select {
	case a.streamDone <- struct{}{}:
	default:
	}

	if len(a.streamEvents) > 0 {
		for _, event := range a.streamEvents {
			callback(event)
		}
		return nil
	}

	if callback != nil {
		callback(common.ChatStreamData{Status: common.ChatStreamStatusFinished, Data: "fixed text"})
	}
	return nil
}
func (a *aiCommandTestAPI) GetUpdatableResult(ctx context.Context, resultId string) *plugin.UpdatableResult {
	title := "AI command"
	subTitle := ""
	preview := plugin.WoxPreview{}
	actions := []plugin.QueryResultAction{}
	tails := []plugin.QueryResultTail{}
	icon := common.WoxImage{}
	return &plugin.UpdatableResult{
		Id:       resultId,
		Title:    &title,
		SubTitle: &subTitle,
		Icon:     &icon,
		Preview:  &preview,
		Actions:  &actions,
		Tails:    &tails,
	}
}
func (a *aiCommandTestAPI) UpdateResult(ctx context.Context, result plugin.UpdatableResult) bool {
	return true
}

func aiCommandTestCommand(defaultAction string) map[string]any {
	command := map[string]any{
		"name":    "Grammar",
		"command": "grammar",
		"model":   `{"Name":"gpt-test","Provider":"openai"}`,
		"prompt":  "Fix grammar: %s",
		"vision":  false,
	}
	if defaultAction != "" {
		command["defaultAction"] = defaultAction
	}
	return command
}

func aiCommandVisionTestCommand(defaultAction string) map[string]any {
	command := aiCommandTestCommand(defaultAction)
	command["vision"] = true
	return command
}

func findAICommandAction(t *testing.T, actions []plugin.QueryResultAction, name string) plugin.QueryResultAction {
	t.Helper()

	for _, action := range actions {
		if action.Name == name {
			return action
		}
	}
	t.Fatalf("action %q not found in %#v", name, actions)
	return plugin.QueryResultAction{}
}

func TestAICommandQueryCommandIsLazyAndDefaultsToRun(t *testing.T) {
	empty := (&Plugin{api: newAICommandTestAPI(t, nil)}).Query(t.Context(), plugin.Query{TriggerKeyword: "ai"})
	require.Empty(t, empty.Results)
	require.Equal(t, &plugin.QueryEmptyState{Title: "i18n:plugin_ai_command_no_commands", SubTitle: "i18n:plugin_ai_command_setup_hint"}, empty.EmptyState)

	command := aiCommandTestCommand("")
	command["model"] = `{"Name":"ds","Provider":"deepseek"}`
	command["reasoningEffort"] = "future"
	command["extraBody"] = `{"temperature":0}`
	api := newAICommandTestAPI(t, []map[string]any{command})
	p := &Plugin{api: api}

	prompt := p.Query(t.Context(), plugin.Query{TriggerKeyword: "ai", Command: "grammar"})
	require.Empty(t, prompt.Results)
	require.Equal(t, &plugin.QueryEmptyState{Title: "i18n:plugin_ai_command_type_to_start"}, prompt.EmptyState)

	results := p.Query(context.Background(), plugin.Query{Command: "grammar", Search: "this are bad"}).Results
	require.Len(t, results, 1)

	select {
	case <-api.streamDone:
		t.Fatal("querying an AI command should not start the AI stream before an action runs")
	case <-time.After(150 * time.Millisecond):
	}
	require.Equal(t, 0, api.streamCallCount())

	runAction := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run")
	runAndPasteAction := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run_and_paste")
	require.True(t, runAction.IsDefault)
	require.False(t, runAndPasteAction.IsDefault)

	runAction.Action(context.Background(), plugin.ActionContext{ResultId: results[0].Id})
	select {
	case <-api.streamDone:
	case <-time.After(time.Second):
		t.Fatal("Run action did not start the AI stream")
	}
	require.Equal(t, command["reasoningEffort"], api.lastOptions.ReasoningEffort)
	require.Equal(t, command["extraBody"], api.lastOptions.ExtraBody)
	require.Equal(t, common.ChatThinkingModeProviderDefault, api.lastOptions.ThinkingMode)
}

func TestAICommandDefaultActionCanRunAndPaste(t *testing.T) {
	api := newAICommandTestAPI(t, []map[string]any{aiCommandTestCommand("run_and_paste")})
	p := &Plugin{api: api}

	results := p.Query(context.Background(), plugin.Query{Command: "grammar", Search: "this are bad"}).Results
	require.Len(t, results, 1)

	runAction := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run")
	runAndPasteAction := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run_and_paste")
	require.False(t, runAction.IsDefault)
	require.True(t, runAndPasteAction.IsDefault)
	require.Equal(t, 0, api.streamCallCount())
}

func TestAICommandRequestsActiveWindowQueryEnv(t *testing.T) {
	p := &Plugin{}

	metadata := p.GetMetadata()
	params, err := metadata.GetFeatureParamsForQueryEnv()
	require.NoError(t, err)
	require.True(t, params.RequireActiveWindowName)
	require.True(t, params.RequireActiveWindowPid)
	require.True(t, params.RequireActiveWindowIcon)
}

func TestAICommandRunAndPasteNotifiesStreamErrors(t *testing.T) {
	previousShowOverlay := aiCommandShowOverlay
	previousCloseOverlay := aiCommandCloseOverlay
	aiCommandShowOverlay = func(opts textoverlay.Options) {}
	aiCommandCloseOverlay = func(name string) {}
	t.Cleanup(func() {
		aiCommandShowOverlay = previousShowOverlay
		aiCommandCloseOverlay = previousCloseOverlay
	})

	api := newAICommandTestAPI(t, []map[string]any{aiCommandTestCommand("run_and_paste")})
	api.streamEvents = []common.ChatStreamData{
		{Status: common.ChatStreamStatusStreaming, Data: "partial answer"},
		{Status: common.ChatStreamStatusError, Data: "model failed"},
	}
	p := &Plugin{api: api}

	results := p.Query(context.Background(), plugin.Query{Command: "grammar", Search: "this are bad"}).Results
	require.Len(t, results, 1)

	runAndPasteAction := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run_and_paste")
	runAndPasteAction.Action(context.Background(), plugin.ActionContext{ResultId: results[0].Id})

	require.Equal(t, "AI command action failed: model failed", api.waitForNotification(t))
}

func TestAICommandRunAndPasteSendsAnswerThroughAPI(t *testing.T) {
	previousShow, previousClose := aiCommandShowOverlay, aiCommandCloseOverlay
	closed := make(chan struct{}, 2)
	aiCommandShowOverlay = func(textoverlay.Options) {}
	aiCommandCloseOverlay = func(string) { closed <- struct{}{} }
	t.Cleanup(func() { aiCommandShowOverlay, aiCommandCloseOverlay = previousShow, previousClose })

	api := newAICommandTestAPI(t, []map[string]any{aiCommandTestCommand("run_and_paste")})
	api.pasteOptions = make(chan plugin.PasteOption, 1)
	p := &Plugin{api: api}
	ctx := t.Context()
	results := p.Query(ctx, plugin.Query{Command: "grammar", Search: "this are bad"}).Results
	require.Len(t, results, 1)

	action := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run_and_paste")
	action.Action(ctx, plugin.ActionContext{ResultId: results[0].Id})
	for range 2 {
		select {
		case <-closed:
		case <-time.After(time.Second):
			t.Fatal("Run and Paste did not close its overlay")
		}
	}
	select {
	case option := <-api.pasteOptions:
		require.Equal(t, plugin.CopyTypePlainText, option.Type)
		require.Equal(t, "fixed text", option.Text)
	default:
		t.Fatal("Run and Paste did not call the Paste API")
	}
}

func TestAICommandRunAndPasteShowsLoadingOverlayBeforeStream(t *testing.T) {
	previousShowOverlay := aiCommandShowOverlay
	previousCloseOverlay := aiCommandCloseOverlay
	events := make(chan string, 2)
	closed := make(chan struct{})
	aiCommandShowOverlay = func(opts textoverlay.Options) {
		if opts.Loading {
			events <- "loading"
		} else {
			events <- "not loading"
		}
	}
	aiCommandCloseOverlay = func(name string) { close(closed) }
	t.Cleanup(func() {
		aiCommandShowOverlay = previousShowOverlay
		aiCommandCloseOverlay = previousCloseOverlay
	})

	api := newAICommandTestAPI(t, []map[string]any{aiCommandTestCommand("run_and_paste")})
	api.beforeStream = func() { events <- "stream" }
	api.streamEvents = []common.ChatStreamData{
		{Status: common.ChatStreamStatusStreaming, Data: "partial answer"},
		{Status: common.ChatStreamStatusError, Data: "model failed"},
	}
	p := &Plugin{api: api}

	results := p.Query(context.Background(), plugin.Query{Command: "grammar", Search: "this are bad"}).Results
	require.Len(t, results, 1)

	runAndPasteAction := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run_and_paste")
	runAndPasteAction.Action(context.Background(), plugin.ActionContext{ResultId: results[0].Id})

	// Wait for the worker to finish before assertions or restoring global hooks.
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for run-and-paste worker")
	}
	for _, expected := range []string{"loading", "stream"} {
		select {
		case event := <-events:
			require.Equal(t, expected, event)
		default:
			t.Fatalf("missing %s event", expected)
		}
	}
	require.Equal(t, "AI command action failed: model failed", api.waitForNotification(t))
}

func TestAICommandSelectionUsesExplicitActionsAndSkipsPasteForVision(t *testing.T) {
	t.Run("text selection can default to run and paste", func(t *testing.T) {
		api := newAICommandTestAPI(t, []map[string]any{aiCommandTestCommand("run_and_paste")})
		p := &Plugin{api: api}

		results := p.querySelection(context.Background(), plugin.Query{
			Type: plugin.QueryTypeSelection,
			Selection: selection.Selection{
				Type: selection.SelectionTypeText,
				Text: "this are bad",
			},
		})
		require.Len(t, results, 1)

		runAction := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run")
		runAndPasteAction := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run_and_paste")
		require.False(t, runAction.IsDefault)
		require.True(t, runAndPasteAction.IsDefault)
		require.Equal(t, 0, api.streamCallCount())
	})

	t.Run("vision selection only exposes run", func(t *testing.T) {
		api := newAICommandTestAPI(t, []map[string]any{aiCommandVisionTestCommand("run_and_paste")})
		p := &Plugin{api: api}

		results := p.querySelection(context.Background(), plugin.Query{
			Type: plugin.QueryTypeSelection,
			Selection: selection.Selection{
				Type:      selection.SelectionTypeFile,
				FilePaths: []string{"/tmp/image.png"},
			},
		})
		require.Len(t, results, 1)

		runAction := findAICommandAction(t, results[0].Actions, "i18n:plugin_ai_command_run")
		require.True(t, runAction.IsDefault)
		for _, action := range results[0].Actions {
			require.NotEqual(t, "i18n:plugin_ai_command_run_and_paste", action.Name)
		}
		require.Equal(t, 0, api.streamCallCount())
	})
}

func (api *aiCommandTestAPI) ShowToastMsg(ctx context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	api.Notify(ctx, option.Message)
	return plugin.ShowToastMsgResult{Success: true}
}

func (a *aiCommandTestAPI) streamCallCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.streamCalls
}

func (a *aiCommandTestAPI) waitForNotification(t *testing.T) string {
	t.Helper()

	select {
	case notification := <-a.notifyCh:
		return notification
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for notification")
		return ""
	}
}
