package wasm

import (
	"context"
	"testing"
	"time"
	"wox/common"
	"wox/plugin"
	"wox/util/permission"

	"github.com/stretchr/testify/require"
)

// Keep the real transport and Core subscriptions while replacing external effects.
type sdkFixtureAPI struct {
	plugin.API
	logs          []string
	refreshed     []string
	stream        common.ChatStreamFunc
	streamCtx     context.Context
	model         common.Model
	conversations []common.Conversation
	options       common.ChatOptions
}

func (a *sdkFixtureAPI) Log(_ context.Context, _ plugin.LogLevel, msg string) {
	a.logs = append(a.logs, msg)
}

func (a *sdkFixtureAPI) RefreshGlance(_ context.Context, ids []string) { a.refreshed = ids }

func (a *sdkFixtureAPI) GetUpdatableResult(_ context.Context, id string) *plugin.UpdatableResult {
	if id != "row" {
		return nil
	}
	title := "snapshot"
	return &plugin.UpdatableResult{Id: id, Title: &title, DragData: &plugin.QueryResultDragData{Type: "files", Files: []string{"/tmp/example"}}}
}

func (a *sdkFixtureAPI) RemoveResult(_ context.Context, opt plugin.RemoveResultOption) plugin.RemoveResultResult {
	return plugin.RemoveResultResult{Success: opt.ResultId == "row" && opt.SelectedResultId == "next"}
}

func (a *sdkFixtureAPI) Screenshot(_ context.Context, opt plugin.ScreenshotOption) plugin.ScreenshotResult {
	if !opt.AutoConfirm || !opt.HideAnnotationToolbar {
		return plugin.ScreenshotResult{}
	}
	return plugin.ScreenshotResult{Success: true, ScreenshotPath: "image.png"}
}

func (a *sdkFixtureAPI) GetOSPermissionStatus(_ context.Context, opt plugin.OSPermissionOption) plugin.OSPermissionResult {
	if opt.Permission != permission.OSPermissionMicrophone {
		return plugin.OSPermissionResult{}
	}
	return plugin.OSPermissionResult{Status: permission.OSPermissionNotDetermined}
}

func (a *sdkFixtureAPI) RequestOSPermission(_ context.Context, opt plugin.OSPermissionOption) plugin.OSPermissionResult {
	if opt.Reason != "Record" {
		return plugin.OSPermissionResult{}
	}
	return plugin.OSPermissionResult{Status: permission.OSPermissionGranted}
}

func (a *sdkFixtureAPI) GetPluginInfo(_ context.Context, opt plugin.GetPluginInfoOption) plugin.GetPluginInfoResult {
	return plugin.GetPluginInfoResult{PluginId: opt.PluginId, Ready: opt.PluginId == "other"}
}

func (a *sdkFixtureAPI) ListPluginTools(_ context.Context, opt plugin.ListPluginToolsOption) plugin.ListPluginToolsResult {
	return plugin.ListPluginToolsResult{Tools: []plugin.PluginToolListItem{{PluginId: opt.PluginId, Tool: plugin.PluginToolDescriptor{Name: "echo"}}}}
}

func (a *sdkFixtureAPI) InvokePluginTool(_ context.Context, opt plugin.InvokePluginToolOption) plugin.InvokePluginToolResult {
	if opt.PluginId != "other" || opt.Name != "echo" {
		return plugin.InvokePluginToolResult{}
	}
	return plugin.InvokePluginToolResult{Output: map[string]any{"value": opt.Arguments["n"]}}
}

func (a *sdkFixtureAPI) AIChatStream(ctx context.Context, model common.Model, messages []common.Conversation, options common.ChatOptions, callback common.ChatStreamFunc) error {
	a.streamCtx, a.stream = ctx, callback
	a.model, a.conversations, a.options = model, messages, options
	return nil
}

func TestWasmSDKCoreAPIs(t *testing.T) {
	_, wp, instance := loadFixturePlugin(t, 1024, nil)
	api := &sdkFixtureAPI{API: instance.API}
	wp.setAPI(api)
	ctx := context.Background()
	response, err := wp.QueryWithError(ctx, plugin.Query{Search: "core-api"})
	require.NoError(t, err)
	require.Len(t, response.Results, 1)
	row := response.Results[0]
	require.JSONEq(t, `["snapshot",true,true,true,"image.png","notDetermined","granted",true,7]`, row.Title)
	require.NotNil(t, row.DragData)
	require.Equal(t, []string{"/tmp/example"}, row.DragData.Files)
	require.Len(t, instance.DragOutCallbacks, 1)
	for _, status := range []plugin.DragOutStatus{plugin.DragOutStatusCancelInSource, plugin.DragOutStatusSuccess} {
		instance.DragOutCallbacks[0](ctx, plugin.DragOutEvent{ResultId: "row", Status: status})
	}
	require.Equal(t, []string{"drag row CancelInSource", "drag row Success"}, api.logs)
}

func TestWasmSDKGlance(t *testing.T) {
	_, wp, instance := loadFixturePlugin(t, 1024, nil)
	api := &sdkFixtureAPI{API: instance.API}
	wp.setAPI(api)
	ctx := context.Background()
	response := wp.Glance(ctx, plugin.GlanceRequest{Ids: []string{"clock"}, Reason: plugin.GlanceRefreshReasonWindowShown})
	require.Len(t, response.Items, 1)
	item := response.Items[0]
	require.Equal(t, "WindowShown", item.Text)
	require.NotNil(t, item.Action)
	require.NotNil(t, item.Action.Action)
	item.Action.Action(ctx, plugin.GlanceActionContext{GlanceId: item.Id, ActionId: item.Action.Id})
	require.Equal(t, []string{"clock", "refresh"}, api.refreshed)
}

func TestWasmSDKChatStream(t *testing.T) {
	host, wp, instance := loadFixturePlugin(t, 1024, nil)
	ctx := context.Background()
	query := plugin.Query{Search: "chat-stream"}
	_, err := wp.QueryWithError(ctx, query)
	require.ErrorContains(t, err, "no access to ai feature")
	api := &sdkFixtureAPI{API: instance.API}
	wp.setAPI(api)
	for _, status := range []common.ChatStreamDataStatus{common.ChatStreamStatusFinished, common.ChatStreamStatusError} {
		api.logs = nil
		_, err = wp.QueryWithError(ctx, query)
		require.NoError(t, err)
		require.Equal(t, "demo", api.model.Name)
		require.Len(t, api.conversations, 1)
		require.Equal(t, common.ConversationRoleUser, api.conversations[0].Role)
		require.Equal(t, common.ChatThinkingModeNonThinking, api.options.ThinkingMode)
		require.NoError(t, api.streamCtx.Err())
		api.stream(common.ChatStreamData{Status: common.ChatStreamStatusStreaming, Data: "a"})
		api.stream(common.ChatStreamData{Status: status, Data: "ab"})
		require.ErrorIs(t, api.streamCtx.Err(), context.Canceled)
		api.stream(common.ChatStreamData{Status: status, Data: "late"})
		require.Len(t, api.logs, 2)
		require.Equal(t, "Streaming a", api.logs[0])
		require.Contains(t, api.logs[1], " ab")
	}
	_, err = wp.QueryWithError(ctx, query)
	require.NoError(t, err)
	require.NoError(t, api.streamCtx.Err())
	host.Stop(ctx)
	select {
	case <-api.streamCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("host shutdown left an AI stream running")
	}
}

// A provider must never read host files on behalf of a sandboxed guest.
func TestWasmSDKChatRejectsLocalFiles(t *testing.T) {
	for _, raw := range []string{
		`{"CallbackId":"x","Conversations":[{"Images":[{"ImageType":"absolute","ImageData":"/tmp/image"}]}]}`,
		`{"CallbackId":"x","Conversations":[{"Attachments":[{"Kind":"image","URL":"/tmp/image"}]}]}`,
	} {
		_, err := handleAIChatStream(&WasmPlugin{hostCtx: context.Background()}, context.Background(), &sdkFixtureAPI{}, []byte(raw))
		require.Error(t, err)
	}
}
