package wasm

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/require"
	"github.com/tetratelabs/wazero/api"
)

type callbackTestAPI struct {
	plugin.API
	window    plugin.CreateWindowOption
	download  plugin.StartDownloadOption
	audio     plugin.PlayAudioOption
	hotkey    plugin.OnHotkeyOption
	toolbar   plugin.ToolbarMsg
	delivered []string
	waiting   chan context.Context
	release   chan struct{}
}

func TestWasmBindsSameActionIDsToTheirResultRows(t *testing.T) {
	_, wp, inst := loadFixturePlugin(t, 1024, nil)
	ctx := t.Context()
	rec := &recordingAPI{API: inst.API}
	wp.setAPI(rec)
	query := plugin.Query{SessionId: "rows", Id: "query", Search: "row_actions"}
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, query.SessionId), query.Id)
	resp, err := wp.QueryWithError(ctx, query)
	require.NoError(t, err)
	require.Len(t, resp.Results, 2)
	for _, index := range []int{0, 1, 0} {
		row := resp.Results[index]
		for _, action := range row.Actions {
			actionCtx := plugin.ActionContext{ResultId: row.Id, ResultActionId: action.Id, HostCallbackId: action.HostCallbackId}
			if action.Type == plugin.QueryResultActionTypeForm {
				wp.CreateFormActionProxy(action.Id)(ctx, plugin.FormActionContext{ActionContext: actionCtx, Values: map[string]string{"name": "new"}})
			} else {
				wp.CreateActionProxy(action.Id)(ctx, actionCtx)
			}
		}
	}
	require.Equal(t, []string{"first:open", "first:edit:new", "second:open", "second:edit:new", "first:open", "first:edit:new"}, rec.copiedTexts)
}

func TestWasmReleasingQueryDoesNotRecoverClosedGuest(t *testing.T) {
	_, wp, _ := loadFixturePlugin(t, 1024, nil)
	ctx := t.Context()
	generation := wp.moduleGeneration.Load()
	releaseOld := wp.bindQueryRelease("old-session", "old-query")
	require.NoError(t, wp.mod.Close(ctx))
	require.NoError(t, releaseOld(ctx))
	require.Equal(t, generation, wp.moduleGeneration.Load())
	require.Zero(t, wp.memoryBytes())

	// A delayed eviction must not release a replacement's callbacks even if all IDs match.
	query := plugin.Query{SessionId: "old-session", Id: "old-query", Search: "row_actions"}
	resp, err := wp.QueryWithError(ctx, query)
	require.NoError(t, err)
	require.Greater(t, wp.moduleGeneration.Load(), generation)
	action := resp.Results[0].Actions[0]
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, query.SessionId), query.Id)
	params := map[string]any{"ResultId": resp.Results[0].Id, "ActionId": action.Id, "HostCallbackId": action.HostCallbackId}
	rec := &recordingAPI{API: wp.resolveAPI()}
	wp.setAPI(rec)
	require.NoError(t, releaseOld(ctx))
	_, err = wp.callGuest(ctx, "action", params)
	require.NoError(t, err)
	require.Equal(t, []string{"first:open"}, rec.copiedTexts)

	releaseCurrent := wp.bindQueryRelease(query.SessionId, query.Id)
	require.NoError(t, releaseCurrent(ctx))
	_, err = wp.callGuest(ctx, "action", params)
	require.ErrorContains(t, err, "callback unavailable")
}

func (a *callbackTestAPI) CreateWindow(_ context.Context, o plugin.CreateWindowOption) plugin.CreateWindowResult {
	a.window = o
	return plugin.CreateWindowResult{WindowResult: plugin.WindowResult{Success: true}, WindowID: "test"}
}

func (a *callbackTestAPI) StartDownload(_ context.Context, o plugin.StartDownloadOption) plugin.StartDownloadResult {
	a.download = o
	return plugin.StartDownloadResult{Success: true}
}

func (a *callbackTestAPI) PlayAudio(_ context.Context, o plugin.PlayAudioOption) plugin.PlayAudioResult {
	a.audio = o
	return plugin.PlayAudioResult{Success: true, SessionID: "audio"}
}

func (a *callbackTestAPI) OnHotkey(_ context.Context, o plugin.OnHotkeyOption) plugin.OnHotkeyResult {
	a.hotkey = o
	return plugin.OnHotkeyResult{Success: true}
}

func (a *callbackTestAPI) ShowToolbarMsg(_ context.Context, msg plugin.ToolbarMsg) {
	a.toolbar = msg
}

// Record the wire call because a managed toolbar snapshot is optional in ABI v1.
type guestRequestRecorder struct {
	api.Function
	memory   api.Memory
	requests []guestEnvelope
}

func (r *guestRequestRecorder) Call(ctx context.Context, args ...uint64) ([]uint64, error) {
	raw, _ := r.memory.Read(uint32(args[0]), uint32(args[1]))
	var request guestEnvelope
	if err := json.Unmarshal(raw, &request); err != nil {
		return nil, err
	}
	r.requests = append(r.requests, request)
	return r.Function.Call(ctx, args...)
}

// A cleanup queued by the UI may run before or after a new guest reuses both IDs.
func TestWasmPreviewAndToolbarCleanupStaysWithOriginalGuest(t *testing.T) {
	_, wp, instance := loadFixturePlugin(t, 1024, nil)
	ctx := t.Context()
	rec := &callbackTestAPI{API: instance.API}
	wp.setAPI(rec)
	query := plugin.Query{SessionId: "window", Id: "query", Search: "preview_and_toolbar"}
	publish := func() (plugin.PluginPreviewHost, plugin.ToolbarMsg) {
		response, err := wp.QueryWithError(ctx, query)
		require.NoError(t, err)
		require.NotNil(t, response.PluginPreview)
		require.Equal(t, "document", response.PluginPreview.WoxViewID)
		require.NotNil(t, response.PluginPreview.HostCallbacks)
		require.Equal(t, "snapshot", rec.toolbar.HostSnapshotId)
		require.NotNil(t, rec.toolbar.ReleaseSnapshot)
		return response.PluginPreview.HostCallbacks, rec.toolbar
	}

	oldPreview, oldToolbar := publish()
	generation := wp.moduleGeneration.Load()
	require.NoError(t, wp.mod.Close(ctx))
	const resultID = "plugin-preview:wasm-fixture-test"
	hide := plugin.WoxViewPreviewEvent{Type: plugin.WoxViewPreviewEventHide}
	require.ErrorIs(t, oldPreview.DispatchWoxViewPreviewEvent(ctx, resultID, "document", hide), context.Canceled)
	require.ErrorIs(t, oldPreview.ReleasePluginPreview(ctx, resultID, "document"), context.Canceled)
	oldToolbar.ReleaseSnapshot(ctx)
	require.Equal(t, generation, wp.moduleGeneration.Load())
	require.Zero(t, wp.memoryBytes())

	currentPreview, currentToolbar := publish()
	wire := &guestRequestRecorder{Function: wp.fnHandle, memory: wp.mod.Memory()}
	wp.fnHandle = wire
	require.ErrorIs(t, oldPreview.ReleasePluginPreview(ctx, resultID, "document"), context.Canceled)
	oldToolbar.ReleaseSnapshot(ctx)
	require.Empty(t, wire.requests)

	require.NoError(t, currentPreview.DispatchWoxViewPreviewEvent(ctx, resultID, "document", hide))
	require.Equal(t, []string{"preview event delivered"}, rec.delivered)
	require.NoError(t, currentPreview.ReleasePluginPreview(ctx, resultID, "document"))
	require.NoError(t, currentPreview.DispatchWoxViewPreviewEvent(ctx, resultID, "document", hide))
	require.Len(t, rec.delivered, 1, "the live preview's release must remove its callback")
	wire.requests = nil
	currentToolbar.ReleaseSnapshot(ctx)
	require.Len(t, wire.requests, 1)
	require.Equal(t, "retireToolbarSnapshot", wire.requests[0].Method)
	require.Equal(t, map[string]any{"HostSnapshotId": "snapshot"}, wire.requests[0].Params)
}

func (a *callbackTestAPI) Log(ctx context.Context, _ plugin.LogLevel, msg string) {
	if msg == "wait for stop" {
		a.waiting <- ctx
		<-a.release
	}
	if strings.HasSuffix(msg, "event delivered") || strings.HasPrefix(msg, "hotkey ") {
		a.delivered = append(a.delivered, msg)
	}
}

func TestWasmStopDrainsActiveGuestCall(t *testing.T) {
	host, wp, inst := loadFixturePlugin(t, 1024, nil)
	rec := &callbackTestAPI{API: inst.API, waiting: make(chan context.Context, 1), release: make(chan struct{})}
	wp.setAPI(rec)
	queryDone := make(chan error, 1)
	go func() {
		_, err := wp.QueryWithError(t.Context(), plugin.Query{Search: "wait_for_stop"})
		queryDone <- err
	}()
	var call context.Context
	select {
	case call = <-rec.waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("guest did not enter host call")
	}
	stopped := make(chan struct{})
	go func() { host.UnloadPlugin(context.Background(), inst.Metadata); close(stopped) }()
	select {
	case <-call.Done():
	case <-time.After(3 * time.Second):
		close(rec.release)
		t.Fatal("unload did not cancel call")
	}
	select {
	case <-stopped:
		close(rec.release)
		t.Fatal("unload returned while guest was using the module")
	default:
	}
	close(rec.release)
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("unload did not drain")
	}
	require.Error(t, <-queryDone)
	require.Zero(t, host.InProcessMemoryBytes())
	_, err := wp.QueryWithError(t.Context(), plugin.Query{Search: "after stop"})
	require.ErrorIs(t, err, context.Canceled)
}

// Both generations allocate the same callback IDs in a real Rust guest.
func TestWasmRecoveryIsolatesResourceCallbacksAndHotkeys(t *testing.T) {
	_, wp, inst := loadFixturePlugin(t, 1024, nil)
	ctx := t.Context()
	rec := &callbackTestAPI{API: inst.API}
	wp.setAPI(rec)
	reset, cancelReset := context.WithTimeout(ctx, 100*time.Millisecond)
	_, err := wp.QueryWithError(reset, plugin.Query{Search: "spin"})
	cancelReset()
	require.ErrorIs(t, err, context.DeadlineExceeded)
	query := plugin.Query{Search: "resource_callbacks"}
	_, err = wp.QueryWithError(ctx, query)
	require.NoError(t, err)
	oldWindow, oldDownload, oldAudio, oldHotkey := rec.window, rec.download, rec.audio, rec.hotkey
	spin, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	_, err = wp.QueryWithError(spin, plugin.Query{Search: "spin"})
	cancel()
	require.ErrorIs(t, err, context.DeadlineExceeded)
	event := plugin.HotkeyEvent{ItemID: "row", ActivationID: "press", Phase: plugin.HotkeyPhaseStarted}
	oldHotkey.Callback(ctx, event)
	require.Zero(t, wp.memoryBytes(), "an obsolete callback must not revive the guest")
	_, err = wp.QueryWithError(ctx, query)
	require.NoError(t, err)
	oldWindow.OnEvent(ctx, plugin.WindowEvent{})
	oldAudio.OnEvent(ctx, plugin.AudioEvent{})
	oldHotkey.Callback(ctx, event)
	require.False(t, oldDownload.OnProgress(ctx, plugin.DownloadStatus{}))
	require.Empty(t, rec.delivered)
	oldWindow.Release()
	rec.window.OnEvent(ctx, plugin.WindowEvent{})
	rec.audio.OnEvent(ctx, plugin.AudioEvent{})
	require.True(t, rec.download.OnProgress(ctx, plugin.DownloadStatus{}))
	rec.hotkey.Callback(ctx, event)
	require.Equal(t, []string{"window event delivered", "audio event delivered", "download event delivered", "hotkey row press Started"}, rec.delivered)
}
