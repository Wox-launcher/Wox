package wasm

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type radioBridgeAPI struct {
	*plugin.APIImpl
	t *testing.T

	mu                 sync.Mutex
	settings           map[string]string
	playCalls          []plugin.PlayAudioOption
	audioCallbacks     map[string]func(context.Context, plugin.AudioEvent)
	controlCalls       []plugin.ControlAudioOption
	previewUpdates     []plugin.UpdatePluginPreviewOption
	previewDataUpdates []plugin.UpdatePluginPreviewDataOption
	resultUpdates      []plugin.UpdatableResult
	refreshCalls       []plugin.RefreshQueryParam
	leaveHandler       func(context.Context)
	unloadHandler      func(context.Context)
	nextAudioSession   int
}

func newRadioBridgeAPI(t *testing.T, impl *plugin.APIImpl) *radioBridgeAPI {
	return &radioBridgeAPI{
		APIImpl:        impl,
		t:              t,
		settings:       make(map[string]string),
		audioCallbacks: make(map[string]func(context.Context, plugin.AudioEvent)),
	}
}

func (a *radioBridgeAPI) GetTranslation(_ context.Context, key string) string {
	if key == "radio_locale" {
		return "en-US"
	}
	return key
}

func (a *radioBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}

func (a *radioBridgeAPI) GetSetting(_ context.Context, key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings[key]
}

func (a *radioBridgeAPI) SetSetting(_ context.Context, opt plugin.SetSettingOption) plugin.SetSettingResult {
	a.mu.Lock()
	a.settings[opt.Key] = opt.Value
	a.mu.Unlock()
	return plugin.SetSettingResult{Success: true}
}

func (a *radioBridgeAPI) CreateAlarm(_ context.Context, opt plugin.CreateAlarmOption) plugin.CreateAlarmResult {
	return plugin.CreateAlarmResult{
		Success: true,
		Alarm:   plugin.PluginAlarm{Name: opt.Name, Data: opt.Data},
	}
}

func (a *radioBridgeAPI) ClearAllAlarms(_ context.Context, _ plugin.ClearAllAlarmsOption) plugin.ClearAllAlarmsResult {
	return plugin.ClearAllAlarmsResult{Success: true}
}

func (a *radioBridgeAPI) PlayAudio(_ context.Context, opt plugin.PlayAudioOption) plugin.PlayAudioResult {
	a.mu.Lock()
	a.nextAudioSession++
	sid := fmt.Sprintf("audio-sess-%d", a.nextAudioSession)
	a.playCalls = append(a.playCalls, opt)
	if opt.OnEvent != nil {
		a.audioCallbacks[sid] = opt.OnEvent
	}
	a.mu.Unlock()
	return plugin.PlayAudioResult{Success: true, SessionID: sid}
}

func (a *radioBridgeAPI) ControlAudio(_ context.Context, opt plugin.ControlAudioOption) plugin.ControlAudioResult {
	a.mu.Lock()
	a.controlCalls = append(a.controlCalls, opt)
	a.mu.Unlock()
	return plugin.ControlAudioResult{Success: true}
}

func (a *radioBridgeAPI) UpdatePluginPreview(_ context.Context, opt plugin.UpdatePluginPreviewOption) plugin.UpdatePluginPreviewResult {
	a.mu.Lock()
	a.previewUpdates = append(a.previewUpdates, opt)
	a.mu.Unlock()
	return plugin.UpdatePluginPreviewResult{Success: true}
}

func (a *radioBridgeAPI) UpdatePluginPreviewData(_ context.Context, opt plugin.UpdatePluginPreviewDataOption) plugin.UpdatePluginPreviewDataResult {
	a.mu.Lock()
	a.previewDataUpdates = append(a.previewDataUpdates, opt)
	a.mu.Unlock()
	return plugin.UpdatePluginPreviewDataResult{Success: true}
}

func (a *radioBridgeAPI) UpdateResult(_ context.Context, res plugin.UpdatableResult) bool {
	a.mu.Lock()
	a.resultUpdates = append(a.resultUpdates, res)
	a.mu.Unlock()
	return true
}

func (a *radioBridgeAPI) RefreshQuery(_ context.Context, param plugin.RefreshQueryParam) {
	a.mu.Lock()
	a.refreshCalls = append(a.refreshCalls, param)
	a.mu.Unlock()
}

func (a *radioBridgeAPI) OnLeavePluginQuery(_ context.Context, cb func(context.Context)) {
	a.mu.Lock()
	a.leaveHandler = cb
	a.mu.Unlock()
}

func (a *radioBridgeAPI) OnUnload(_ context.Context, cb func(context.Context)) {
	a.mu.Lock()
	a.unloadHandler = cb
	a.mu.Unlock()
}

func (a *radioBridgeAPI) OnSettingChanged(_ context.Context, _ func(context.Context, string, string)) {
}
func (a *radioBridgeAPI) OnDeepLink(_ context.Context, _ func(context.Context, map[string]string)) {}
func (a *radioBridgeAPI) OnMRURestore(_ context.Context, _ func(context.Context, plugin.MRUData) (*plugin.QueryResult, error)) {
}

func TestWasmRadioEndToEnd(t *testing.T) {
	pluginDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Radio"))
	require.NoError(t, err)
	wasmPath := filepath.Join(pluginDir, "plugin.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("Radio WASM artifact not built at %s", wasmPath)
	}

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	require.NoError(t, util.GetLocation().Init())

	metaRaw, err := os.ReadFile(filepath.Join(pluginDir, "plugin.json"))
	require.NoError(t, err)
	var meta plugin.Metadata
	require.NoError(t, json.Unmarshal(metaRaw, &meta))
	meta.Directory = pluginDir
	require.NotNil(t, meta.Permissions)
	assert.True(t, meta.Permissions.AllowCustomNetwork)

	var promptMu sync.Mutex
	var promptedHosts [][]string
	plugin.SetNetworkPermissionReviewPresenter(func(_ context.Context, req plugin.NetworkPermissionReviewRequest) ([]bool, error) {
		promptMu.Lock()
		promptedHosts = append(promptedHosts, append([]string(nil), req.Hosts...))
		promptMu.Unlock()
		choices := make([]bool, len(req.Hosts))
		for i, h := range req.Hosts {
			choices[i] = h != "denied.example.com"
		}
		return choices, nil
	})
	defer plugin.SetNetworkPermissionReviewPresenter(nil)

	ctx := context.Background()
	inst := &plugin.Instance{Metadata: meta}
	bridge := newRadioBridgeAPI(t, plugin.NewAPI(inst).(*plugin.APIImpl))

	// Pre-seed SQLite cache catalog so Init loads stations without network access.
	seedRes := bridge.DBExec(ctx, plugin.DBExecOption{
		Database: "radio_catalog",
		Scope:    plugin.DBScopeCache,
		Batch: []plugin.DBStatement{
			{SQL: "CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)"},
			{SQL: `CREATE TABLE IF NOT EXISTS stations (
				rank INTEGER NOT NULL,
				stationuuid TEXT PRIMARY KEY,
				name TEXT NOT NULL,
				name_lower TEXT NOT NULL,
				url_resolved TEXT NOT NULL,
				countrycode TEXT NOT NULL,
				country TEXT NOT NULL,
				language TEXT NOT NULL,
				languages_norm TEXT NOT NULL,
				tags TEXT NOT NULL,
				tags_norm TEXT NOT NULL,
				bitrate INTEGER NOT NULL,
				favicon TEXT NOT NULL
			)`},
			{SQL: "CREATE TABLE IF NOT EXISTS categories (kind TEXT NOT NULL, value TEXT NOT NULL, name TEXT NOT NULL, stationcount INTEGER NOT NULL, PRIMARY KEY(kind, value))"},
			{
				SQL:  "INSERT INTO meta (key, value) VALUES (?, ?)",
				Args: []any{"updated_at_ms", fmt.Sprintf("%d", time.Now().UnixMilli())},
			},
			{
				SQL:  "INSERT INTO meta (key, value) VALUES (?, ?)",
				Args: []any{"stage", "full"},
			},
			{
				SQL: "INSERT INTO stations (rank, stationuuid, name, name_lower, url_resolved, countrycode, country, language, languages_norm, tags, tags_norm, bitrate, favicon) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
				RowsArgs: [][]any{
					{0, "st-jazz", "Smooth Jazz NYC", "smooth jazz nyc", "https://stream.example.com/jazz.mp3", "US", "United States", "english", ",english,", "jazz,lounge", ",jazz,lounge,", 128, "https://img.example.com/jazz.png"},
					{1, "st-rock", "Berlin Rock FM", "berlin rock fm", "https://stream-rock.example.com/rock.mp3", "DE", "Germany", "german", ",german,", "rock", ",rock,", 192, ""},
					{2, "st-pop", "Tokyo Pop", "tokyo pop", "https://stream.example.com/pop.mp3", "JP", "Japan", "japanese", ",japanese,", "pop", ",pop,", 256, ""},
					{3, "st-denied", "Blocked Talk FM", "blocked talk fm", "https://denied.example.com/denied.mp3", "US", "United States", "english", ",english,", "talk", ",talk,", 64, ""},
				},
			},
		},
	})
	require.True(t, seedRes.Success, seedRes.ErrMsg)

	host := newWasmHost()
	require.NoError(t, host.Start(ctx))
	defer host.Stop(ctx)

	loaded, err := host.LoadPlugin(ctx, meta, pluginDir)
	require.NoError(t, err)
	wp := loaded.(*WasmPlugin)

	wp.Init(ctx, plugin.InitParams{
		API:             bridge,
		PluginDirectory: pluginDir,
	})
	require.NotNil(t, bridge.leaveHandler)
	require.NotNil(t, bridge.unloadHandler)

	// 1. Query returns refinements, 0.42 preview ratio, WoxView scatter-chart preview, quick listen, and 3 stations.
	qRes := wp.Query(ctx, plugin.Query{
		Id:             "q1",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "radio",
		Search:         "",
	})
	require.False(t, qRes.QueryFailed)
	require.NotNil(t, qRes.Layout.ResultPreviewWidthRatio)
	assert.InDelta(t, 0.42, *qRes.Layout.ResultPreviewWidthRatio, 0.001)
	require.Len(t, qRes.Refinements, 3)
	assert.Equal(t, "genre", qRes.Refinements[0].Id)
	assert.Equal(t, "country", qRes.Refinements[1].Id)
	assert.Equal(t, "language", qRes.Refinements[2].Id)
	require.NotNil(t, qRes.PluginPreview)
	assert.Equal(t, plugin.WoxPreviewTypeWoxView, qRes.PluginPreview.PreviewType)
	assert.Contains(t, qRes.PluginPreview.PreviewData, `"scatter-chart"`)
	assert.Contains(t, qRes.PluginPreview.PreviewData, `"signal"`)

	var stationIDs []string
	var jazzResult plugin.QueryResult
	for _, r := range qRes.Results {
		if r.Id == "station:st-jazz" {
			jazzResult = r
		}
		if len(r.Id) > 8 && r.Id[:8] == "station:" {
			stationIDs = append(stationIDs, r.Id)
		}
	}
	assert.Subset(t, stationIDs, []string{"station:st-jazz", "station:st-rock", "station:st-pop", "station:st-denied"})
	require.NotEmpty(t, jazzResult.Actions)

	// 2. Query with refinement genre=jazz filters to Smooth Jazz NYC only.
	qJazz := wp.Query(ctx, plugin.Query{
		Id:             "q2",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "radio",
		Refinements:    map[string]string{"genre": "jazz"},
	})
	require.False(t, qJazz.QueryFailed)
	var jazzFiltered []string
	for _, r := range qJazz.Results {
		if len(r.Id) > 8 && r.Id[:8] == "station:" {
			jazzFiltered = append(jazzFiltered, r.Id)
		}
	}
	assert.Equal(t, []string{"station:st-jazz"}, jazzFiltered)

	// 3. Play Smooth Jazz NYC -> prompts for stream.example.com once, grants it, calls PlayAudio with stripped unapproved ArtworkURL, saved to recent.
	wp.CreateActionProxy(jazzResult.Actions[0].Id)(ctx, plugin.ActionContext{ResultId: jazzResult.Id})
	bridge.mu.Lock()
	require.Len(t, bridge.playCalls, 1)
	playOpt := bridge.playCalls[0]
	cb1 := bridge.audioCallbacks["audio-sess-1"]
	recentRaw := bridge.settings["recent"]
	bridge.mu.Unlock()
	promptMu.Lock()
	require.Equal(t, [][]string{{"stream.example.com"}}, promptedHosts)
	promptMu.Unlock()

	assert.Equal(t, plugin.AudioKindMedia, playOpt.Kind)
	assert.Equal(t, "https://stream.example.com/jazz.mp3", playOpt.URL)
	assert.Equal(t, 8, playOpt.SpectrumBands)
	require.NotNil(t, playOpt.Metadata)
	assert.Equal(t, "Smooth Jazz NYC", playOpt.Metadata.Title)
	assert.Empty(t, playOpt.Metadata.ArtworkURL)
	assert.True(t, playOpt.Metadata.CanNext)
	assert.Contains(t, recentRaw, "st-jazz")
	require.NotNil(t, cb1)

	// Replaying on already-granted stream.example.com does not prompt again.
	wp.CreateActionProxy(jazzResult.Actions[0].Id)(ctx, plugin.ActionContext{ResultId: jazzResult.Id})
	promptMu.Lock()
	assert.Len(t, promptedHosts, 1)
	promptMu.Unlock()
	bridge.mu.Lock()
	cb2 := bridge.audioCallbacks["audio-sess-2"]
	bridge.mu.Unlock()
	require.NotNil(t, cb2)

	// 4. Show preview, deliver Playing + Spectrum events -> UpdatePluginPreview + UpdatePluginPreviewData (1570 radii).
	docID := qRes.PluginPreview.WoxViewID
	previewHost := qRes.PluginPreview.HostCallbacks
	require.NotNil(t, previewHost)
	require.NoError(t, previewHost.DispatchWoxViewPreviewEvent(ctx, "plugin-preview:radio", docID, plugin.WoxViewPreviewEvent{
		Type: plugin.WoxViewPreviewEventShow,
	}))
	cb2(ctx, plugin.AudioEvent{SessionID: "audio-sess-2", Type: plugin.AudioEventPlaying})
	cb2(ctx, plugin.AudioEvent{
		SessionID: "audio-sess-2",
		Type:      plugin.AudioEventSpectrum,
		Spectrum:  []float64{0.2, 0.5, 0.8, 0.6, 0.4, 0.3, 0.2, 0.1},
	})

	bridge.mu.Lock()
	require.NotEmpty(t, bridge.previewUpdates)
	lastPreview := bridge.previewUpdates[len(bridge.previewUpdates)-1]
	require.NotEmpty(t, bridge.previewDataUpdates)
	lastData := bridge.previewDataUpdates[len(bridge.previewDataUpdates)-1]
	bridge.mu.Unlock()

	assert.Contains(t, lastPreview.Preview.PreviewData, "ON AIR")
	assert.Equal(t, docID, lastData.WoxViewID)
	assert.Equal(t, "signal", lastData.WoxViewNodeKey)
	var dataPayload struct {
		PointRadii []float64 `json:"pointRadii"`
	}
	require.NoError(t, json.Unmarshal(lastData.WoxViewData, &dataPayload))
	assert.Len(t, dataPayload.PointRadii, 49*32+2)

	// 5. WoxView controls: toggle -> Pause, volume(65) -> SetVolume(65), favorite -> saved + RefreshQuery.
	require.NoError(t, previewHost.DispatchWoxViewPreviewEvent(ctx, "plugin-preview:radio", docID, plugin.WoxViewPreviewEvent{
		Handler: "toggle",
	}))
	volArgs, _ := json.Marshal([]int{65})
	require.NoError(t, previewHost.DispatchWoxViewPreviewEvent(ctx, "plugin-preview:radio", docID, plugin.WoxViewPreviewEvent{
		Handler: "volume",
		Args:    volArgs,
	}))
	require.NoError(t, previewHost.DispatchWoxViewPreviewEvent(ctx, "plugin-preview:radio", docID, plugin.WoxViewPreviewEvent{
		Handler: "favorite",
	}))

	bridge.mu.Lock()
	require.GreaterOrEqual(t, len(bridge.controlCalls), 3)
	assert.Equal(t, plugin.AudioControlPause, bridge.controlCalls[1].Action)
	assert.Equal(t, plugin.AudioControlSetVolume, bridge.controlCalls[2].Action)
	require.NotNil(t, bridge.controlCalls[2].Volume)
	assert.Equal(t, 65, *bridge.controlCalls[2].Volume)
	favRaw := bridge.settings["favorites"]
	refreshCount := len(bridge.refreshCalls)
	bridge.mu.Unlock()

	assert.Contains(t, favRaw, "st-jazz")
	assert.GreaterOrEqual(t, refreshCount, 1)

	// 6. WoxView "next" button on genre=rock passes interactiveGuestCall and prompts for stream-rock.example.com.
	qRock := wp.Query(ctx, plugin.Query{
		Id:             "q3-rock",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "radio",
		Refinements:    map[string]string{"genre": "rock"},
	})
	require.False(t, qRock.QueryFailed)
	require.NoError(t, previewHost.DispatchWoxViewPreviewEvent(ctx, "plugin-preview:radio", docID, plugin.WoxViewPreviewEvent{
		Handler: "next",
	}))
	bridge.mu.Lock()
	require.Len(t, bridge.playCalls, 3)
	rockOpt := bridge.playCalls[2]
	cb3 := bridge.audioCallbacks["audio-sess-3"]
	bridge.mu.Unlock()
	require.NotNil(t, cb3)
	assert.Equal(t, "https://stream-rock.example.com/rock.mp3", rockOpt.URL)
	promptMu.Lock()
	require.Equal(t, [][]string{{"stream.example.com"}, {"stream-rock.example.com"}}, promptedHosts)
	promptMu.Unlock()

	// 7. AudioEventControl(Next) in genre=pop switches to already-granted Tokyo Pop, and OnUnload stops it.
	qPop := wp.Query(ctx, plugin.Query{
		Id:             "q4-pop",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "radio",
		Refinements:    map[string]string{"genre": "pop"},
	})
	require.False(t, qPop.QueryFailed)

	cb3(ctx, plugin.AudioEvent{
		SessionID: "audio-sess-3",
		Type:      plugin.AudioEventControl,
		Control:   plugin.AudioControlCommandNext,
	})
	bridge.mu.Lock()
	require.Len(t, bridge.playCalls, 4)
	nextOpt := bridge.playCalls[3]
	bridge.mu.Unlock()
	assert.Equal(t, "https://stream.example.com/pop.mp3", nextOpt.URL)

	// 8. Playing a station whose host is denied by the user stops the active session, does not call PlayAudio, and reports an error.
	qTalk := wp.Query(ctx, plugin.Query{
		Id:             "q5-talk",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "radio",
		Refinements:    map[string]string{"genre": "talk"},
	})
	require.False(t, qTalk.QueryFailed)
	var deniedResult plugin.QueryResult
	for _, r := range qTalk.Results {
		if r.Id == "station:st-denied" {
			deniedResult = r
			break
		}
	}
	require.Equal(t, "station:st-denied", deniedResult.Id)
	wp.CreateActionProxy(deniedResult.Actions[0].Id)(ctx, plugin.ActionContext{ResultId: deniedResult.Id})
	bridge.mu.Lock()
	assert.Len(t, bridge.playCalls, 4)
	deniedPreview := bridge.previewUpdates[len(bridge.previewUpdates)-1]
	lastCtrl := bridge.controlCalls[len(bridge.controlCalls)-1]
	bridge.mu.Unlock()
	assert.Contains(t, deniedPreview.Preview.PreviewData, "denied.example.com")
	assert.Equal(t, plugin.AudioControlStop, lastCtrl.Action)
	assert.Equal(t, "audio-sess-4", lastCtrl.SessionID)
	promptMu.Lock()
	require.Equal(t, [][]string{{"stream.example.com"}, {"stream-rock.example.com"}, {"denied.example.com"}}, promptedHosts)
	promptMu.Unlock()

	// 9. OnUnload completes cleanly without panicking when no active session remains.
	bridge.unloadHandler(ctx)
}

func TestWasmRadioAutoReconnect(t *testing.T) {
	pluginDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Radio"))
	require.NoError(t, err)
	wasmPath := filepath.Join(pluginDir, "plugin.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("Radio WASM artifact not built at %s", wasmPath)
	}

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	require.NoError(t, util.GetLocation().Init())

	metaRaw, err := os.ReadFile(filepath.Join(pluginDir, "plugin.json"))
	require.NoError(t, err)
	var meta plugin.Metadata
	require.NoError(t, json.Unmarshal(metaRaw, &meta))
	meta.Directory = pluginDir

	var promptMu sync.Mutex
	var promptCount int
	plugin.SetNetworkPermissionReviewPresenter(func(_ context.Context, req plugin.NetworkPermissionReviewRequest) ([]bool, error) {
		promptMu.Lock()
		promptCount++
		promptMu.Unlock()
		choices := make([]bool, len(req.Hosts))
		for i := range choices {
			choices[i] = true
		}
		return choices, nil
	})
	defer plugin.SetNetworkPermissionReviewPresenter(nil)

	ctx := context.Background()
	inst := &plugin.Instance{Metadata: meta}
	bridge := newRadioBridgeAPI(t, plugin.NewAPI(inst).(*plugin.APIImpl))
	bridge.settings["favorites"] = `[{"stationuuid":"st-live","name":"Suzhou FM","url_resolved":"http://stream.example.com/live.mp3","countrycode":"CN","country":"China","language":"chinese","tags":"music","bitrate":64,"favicon":""}]`

	host := newWasmHost()
	require.NoError(t, host.Start(ctx))
	defer host.Stop(ctx)

	loaded, err := host.LoadPlugin(ctx, meta, pluginDir)
	require.NoError(t, err)
	wp := loaded.(*WasmPlugin)
	wp.Init(ctx, plugin.InitParams{API: bridge, PluginDirectory: pluginDir})

	qRes := wp.Query(ctx, plugin.Query{Id: "q1", SessionId: "s1", Type: plugin.QueryTypeInput, TriggerKeyword: "radio"})
	require.False(t, qRes.QueryFailed)
	var stationRes plugin.QueryResult
	for _, r := range qRes.Results {
		if r.Id == "station:st-live" {
			stationRes = r
			break
		}
	}
	require.Equal(t, "station:st-live", stationRes.Id)
	wp.CreateActionProxy(stationRes.Actions[0].Id)(ctx, plugin.ActionContext{ResultId: stationRes.Id})

	bridge.mu.Lock()
	require.Len(t, bridge.playCalls, 1)
	cb1 := bridge.audioCallbacks["audio-sess-1"]
	bridge.mu.Unlock()

	// Once playback starts, unexpected mid-stream Error/Ended events auto-reconnect up to 3 times without re-prompting.
	cb1(ctx, plugin.AudioEvent{SessionID: "audio-sess-1", Type: plugin.AudioEventPlaying})
	cb1(ctx, plugin.AudioEvent{SessionID: "audio-sess-1", Type: plugin.AudioEventError, Error: "CoreMediaErrorDomain error -16830"})

	bridge.mu.Lock()
	require.Len(t, bridge.playCalls, 2)
	assert.Equal(t, "http://stream.example.com/live.mp3", bridge.playCalls[1].URL)
	cb2 := bridge.audioCallbacks["audio-sess-2"]
	bridge.mu.Unlock()

	cb2(ctx, plugin.AudioEvent{SessionID: "audio-sess-2", Type: plugin.AudioEventEnded})
	bridge.mu.Lock()
	require.Len(t, bridge.playCalls, 3)
	cb3 := bridge.audioCallbacks["audio-sess-3"]
	bridge.mu.Unlock()

	cb3(ctx, plugin.AudioEvent{SessionID: "audio-sess-3", Type: plugin.AudioEventError, Error: "stream stalled"})
	bridge.mu.Lock()
	require.Len(t, bridge.playCalls, 4)
	cb4 := bridge.audioCallbacks["audio-sess-4"]
	bridge.mu.Unlock()

	// Fourth consecutive failure without resuming stable playback stops retrying.
	cb4(ctx, plugin.AudioEvent{SessionID: "audio-sess-4", Type: plugin.AudioEventError, Error: "stream stalled"})
	bridge.mu.Lock()
	assert.Len(t, bridge.playCalls, 4)
	bridge.mu.Unlock()

	promptMu.Lock()
	assert.Equal(t, 1, promptCount)
	promptMu.Unlock()
}
