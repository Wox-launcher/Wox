package wasm

import (
	"context"
	"strings"
	"testing"
	"time"
	"wox/plugin"

	"github.com/stretchr/testify/require"
)

type callbackTestAPI struct {
	plugin.API
	window    plugin.CreateWindowOption
	download  plugin.StartDownloadOption
	audio     plugin.PlayAudioOption
	hotkey    plugin.OnHotkeyOption
	delivered []string
	waiting   chan context.Context
	release   chan struct{}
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
