package wasm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"wox/plugin"
	"wox/util/audio"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type moodistFakeHandle struct {
	mu      sync.Mutex
	stopped bool
	volume  float64
}

func (h *moodistFakeHandle) Pause() error  { return nil }
func (h *moodistFakeHandle) Resume() error { return nil }
func (h *moodistFakeHandle) Stop() error {
	h.mu.Lock()
	h.stopped = true
	h.mu.Unlock()
	return nil
}
func (h *moodistFakeHandle) SetVolume(v float64) error {
	h.mu.Lock()
	h.volume = v
	h.mu.Unlock()
	return nil
}
func (h *moodistFakeHandle) PositionSeconds() float64 { return 0 }
func (h *moodistFakeHandle) DurationSeconds() float64 { return 0 }

type moodistFakeBackend struct {
	mu      sync.Mutex
	starts  []audio.MediaStartOptions
	handles []*moodistFakeHandle
}

func (b *moodistFakeBackend) PlayEffect(_ context.Context, _ string, _ float64) error {
	return nil
}

func (b *moodistFakeBackend) StartMedia(_ context.Context, opts audio.MediaStartOptions, cb audio.BackendCallbacks) (audio.MediaHandle, error) {
	h := &moodistFakeHandle{volume: opts.Volume}
	b.mu.Lock()
	b.starts = append(b.starts, opts)
	b.handles = append(b.handles, h)
	b.mu.Unlock()
	if cb.OnState != nil {
		cb.OnState(audio.StatePlaying, "")
	}
	return h, nil
}

type moodistBridgeAPI struct {
	*plugin.APIImpl
	t         *testing.T
	mu        sync.Mutex
	refreshed int
	updated   []plugin.UpdatableResult
}

func (a *moodistBridgeAPI) GetTranslation(_ context.Context, key string) string { return key }
func (a *moodistBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}
func (a *moodistBridgeAPI) RefreshQuery(_ context.Context, _ plugin.RefreshQueryParam) {
	a.mu.Lock()
	a.refreshed++
	a.mu.Unlock()
}
func (a *moodistBridgeAPI) UpdateResult(_ context.Context, result plugin.UpdatableResult) bool {
	a.mu.Lock()
	a.updated = append(a.updated, result)
	a.mu.Unlock()
	return true
}
func (a *moodistBridgeAPI) ShowToastMsg(_ context.Context, _ plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	return plugin.ShowToastMsgResult{Success: true}
}
func (a *moodistBridgeAPI) MatchStrings(_ context.Context, option plugin.MatchStringsOption) plugin.MatchStringsResult {
	matches := make([]plugin.StringMatch, len(option.Candidates))
	for i, candidate := range option.Candidates {
		if option.Query == "" || containsFold(candidate, option.Query) {
			matches[i] = plugin.StringMatch{Matched: true, Score: 100}
		}
	}
	return plugin.MatchStringsResult{Matches: matches}
}

func TestWasmMoodistPluginIntegration(t *testing.T) {
	initTestWoxDirs(t)
	moodistRoot, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Moodist"))
	require.NoError(t, err)
	wasmPath := filepath.Join(moodistRoot, "target", "wasm32-wasip1", "release", "wox_plugin_moodist.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("moodist wasm binary not built at %s", wasmPath)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(moodistRoot, "plugin.json"))
	require.NoError(t, err)

	var metadata plugin.Metadata
	require.NoError(t, json.Unmarshal(manifestBytes, &metadata))
	require.NoError(t, metadata.ValidatePermissions())

	backend := &moodistFakeBackend{}
	defer audio.SetBackendForTest(backend)()

	pluginDir := t.TempDir()
	wasmBytes, err := os.ReadFile(wasmPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, metadata.Entry), wasmBytes, 0o644))
	for _, relAudio := range []string{
		filepath.Join("sounds", "rain", "heavy-rain.mp3"),
		filepath.Join("sounds", "nature", "campfire.mp3"),
	} {
		dst := filepath.Join(pluginDir, relAudio)
		require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0o755))
		require.NoError(t, os.WriteFile(dst, []byte("ID3"), 0o644))
	}

	inst := &plugin.Instance{
		Metadata:        metadata,
		PluginDirectory: pluginDir,
	}
	innerAPI := plugin.NewAPI(inst).(*plugin.APIImpl)
	bridge := &moodistBridgeAPI{APIImpl: innerAPI, t: t}
	inst.API = bridge

	ctx := context.Background()
	host := &WasmHost{maxMemoryPages: 1024}
	require.NoError(t, host.Start(ctx))
	t.Cleanup(func() { host.Stop(context.Background()) })

	loaded, err := host.LoadPlugin(ctx, metadata, pluginDir)
	require.NoError(t, err)
	wasmPlugin := loaded.(*WasmPlugin)

	require.NoError(t, wasmPlugin.InitWithError(ctx, plugin.InitParams{API: bridge, PluginDirectory: pluginDir}))

	// 1. Empty query returns all 75 sounds.
	allResp, err := wasmPlugin.QueryWithError(ctx, plugin.Query{Id: "q-all", SessionId: "s-1", Search: ""})
	require.NoError(t, err)
	require.Len(t, allResp.Results, 75)

	// 2. Search query filters via MatchStrings.
	rainResp, err := wasmPlugin.QueryWithError(ctx, plugin.Query{Id: "q-rain", SessionId: "s-1", Search: "heavy rain"})
	require.NoError(t, err)
	require.NotEmpty(t, rainResp.Results)
	var heavyRainRes plugin.QueryResult
	for _, r := range rainResp.Results {
		if r.IdentityKey == "moodist:heavy-rain" {
			heavyRainRes = r
			break
		}
	}
	require.Equal(t, "moodist:heavy-rain", heavyRainRes.IdentityKey)

	// 3. Play heavy-rain and campfire concurrently as ambient loops; neither stops the other and GetActiveMediaAudio stays nil.
	wasmPlugin.CreateActionProxy(heavyRainRes.Actions[0].Id)(ctx, plugin.ActionContext{
		ResultId:    heavyRainRes.Id,
		ContextData: heavyRainRes.Actions[0].ContextData,
	})

	campResp, err := wasmPlugin.QueryWithError(ctx, plugin.Query{Id: "q-camp", SessionId: "s-1", Search: "campfire"})
	require.NoError(t, err)
	require.NotEmpty(t, campResp.Results)
	var campfireRes plugin.QueryResult
	for _, r := range campResp.Results {
		if r.IdentityKey == "moodist:campfire" {
			campfireRes = r
			break
		}
	}
	require.Equal(t, "moodist:campfire", campfireRes.IdentityKey)
	wasmPlugin.CreateActionProxy(campfireRes.Actions[0].Id)(ctx, plugin.ActionContext{
		ResultId:    campfireRes.Id,
		ContextData: campfireRes.Actions[0].ContextData,
	})

	backend.mu.Lock()
	require.Len(t, backend.handles, 2)
	assert.True(t, backend.starts[0].Loop)
	assert.True(t, backend.starts[1].Loop)
	assert.False(t, backend.handles[0].stopped)
	assert.False(t, backend.handles[1].stopped)
	backend.mu.Unlock()
	assert.Nil(t, plugin.GetActiveMediaAudio(ctx))

	// 4. Subsequent empty query places both playing sounds under Playing group with their sound icons and 2 tails (status + volume).
	topResp, err := wasmPlugin.QueryWithError(ctx, plugin.Query{Id: "q-top", SessionId: "s-1", Search: ""})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(topResp.Results), 3)
	playingKeys := []string{topResp.Results[0].IdentityKey, topResp.Results[1].IdentityKey}
	assert.ElementsMatch(t, []string{"moodist:heavy-rain", "moodist:campfire"}, playingKeys)
	for _, row := range topResp.Results[:3] {
		assert.True(t, strings.HasPrefix(row.Icon.String(), "relative:images/sounds/"))
		assert.True(t, strings.HasSuffix(row.Icon.String(), "/"+strings.TrimPrefix(row.IdentityKey, "moodist:")+".svg"))
	}
	assert.Equal(t, "i18n:group_playing", topResp.Results[0].Group)
	assert.Equal(t, int64(1000), topResp.Results[0].GroupScore)
	require.Len(t, topResp.Results[0].Tails, 2)
	assert.Equal(t, "i18n:playing_status", topResp.Results[0].Tails[0].Text)
	assert.Equal(t, plugin.QueryResultTailTextCategorySuccess, topResp.Results[0].Tails[0].TextCategory)
	assert.Contains(t, topResp.Results[0].Tails[1].Text, "100%")
	// Non-playing sounds belong to their category group with a lower GroupScore.
	assert.NotEqual(t, "i18n:group_playing", topResp.Results[2].Group)
	assert.Less(t, topResp.Results[2].GroupScore, int64(1000))

	// 5. Lower volume on heavy-rain -> uses UpdateResult in place without calling RefreshQuery.
	var heavyPlaying plugin.QueryResult
	for _, r := range topResp.Results[:2] {
		if r.IdentityKey == "moodist:heavy-rain" {
			heavyPlaying = r
			break
		}
	}
	bridge.mu.Lock()
	refreshedBeforeVol := bridge.refreshed
	bridge.mu.Unlock()
	findAction := func(actions []plugin.QueryResultAction, name string) plugin.QueryResultAction {
		t.Helper()
		for _, action := range actions {
			if action.Name == name {
				return action
			}
		}
		t.Fatalf("missing Moodist action %q", name)
		return plugin.QueryResultAction{}
	}
	volumeDown := findAction(heavyPlaying.Actions, "i18n:action_volume_down")
	wasmPlugin.CreateActionProxy(volumeDown.Id)(ctx, plugin.ActionContext{
		ResultId:    heavyPlaying.Id,
		ContextData: volumeDown.ContextData,
	})
	backend.handles[0].mu.Lock()
	vol0 := backend.handles[0].volume
	backend.handles[0].mu.Unlock()
	backend.handles[1].mu.Lock()
	vol1 := backend.handles[1].volume
	backend.handles[1].mu.Unlock()
	assert.InDelta(t, 0.8, vol0, 0.001)
	assert.InDelta(t, 1.0, vol1, 0.001)

	bridge.mu.Lock()
	refreshed, updated := bridge.refreshed, bridge.updated
	bridge.mu.Unlock()
	assert.Equal(t, refreshedBeforeVol, refreshed)
	require.Len(t, updated, 1)
	assert.Equal(t, heavyPlaying.Id, updated[0].Id)
	require.NotNil(t, updated[0].Tails)
	require.Len(t, *updated[0].Tails, 2)
	assert.Contains(t, (*updated[0].Tails)[1].Text, "80%")
	require.NotNil(t, updated[0].Actions)
	findAction(*updated[0].Actions, "i18n:action_volume_up")
	findAction(*updated[0].Actions, "i18n:action_volume_down")

	// 6. Stop All must still work after the action list has been updated.
	stopAllAction := findAction(*updated[0].Actions, "i18n:action_stop_all")
	wasmPlugin.CreateActionProxy(stopAllAction.Id)(ctx, plugin.ActionContext{
		ResultId:    heavyPlaying.Id,
		ContextData: stopAllAction.ContextData,
	})
	backend.handles[0].mu.Lock()
	stopped0 := backend.handles[0].stopped
	backend.handles[0].mu.Unlock()
	backend.handles[1].mu.Lock()
	stopped1 := backend.handles[1].stopped
	backend.handles[1].mu.Unlock()
	assert.True(t, stopped0)
	assert.True(t, stopped1)
}
