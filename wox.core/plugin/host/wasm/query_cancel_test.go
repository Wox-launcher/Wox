package wasm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/require"
	"github.com/tetratelabs/wazero/api"
)

type queryOutcome struct {
	response plugin.QueryResponse
	err      error
}

// Cancel on the second serialization checkpoint, independently of machine speed.
type cancelWhileEncoding struct {
	context.Context
	cancel context.CancelFunc
	polls  int
}

func (c *cancelWhileEncoding) Err() error {
	c.polls++
	if c.polls == 2 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestWasmCancelWhileEncodingQueryResponse(t *testing.T) {
	_, wp, _ := loadFixturePlugin(t, 1024, nil)
	gen := wp.moduleGeneration.Load()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	probe := &cancelWhileEncoding{Context: ctx, cancel: cancel}
	// Inspect the guest response before the normal query path discards canceled results.
	// The echo handler never polls or calls a host API while constructing the result.
	raw, err := wp.withCallGate(t.Context(), func(runCtx context.Context) (json.RawMessage, error) {
		return wp.invokeGuestLocked(runCtx, probe, "query", plugin.Query{Search: strings.Repeat("x", 128*1024)})
	})
	require.NoError(t, err)
	require.Equal(t, 2, probe.polls)
	var resp plugin.QueryResponse
	require.NoError(t, json.Unmarshal(raw, &resp))
	require.Empty(t, resp.Results)
	next, err := wp.QueryWithError(t.Context(), plugin.Query{Search: "next"})
	require.NoError(t, err)
	require.Len(t, next.Results, 1)
	require.Equal(t, "echo:next", next.Results[0].Title)
	require.Equal(t, gen, wp.moduleGeneration.Load())
}

// Run the real guest while the test controls cancellation at an observed host call.
func startFixtureQuery(ctx context.Context, wp *WasmPlugin, query plugin.Query) <-chan queryOutcome {
	done := make(chan queryOutcome, 1)
	go func() {
		response, err := wp.QueryWithError(ctx, query)
		done <- queryOutcome{response, err}
	}()
	return done
}

func awaitFixtureEvent[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for fixture")
		var zero T
		return zero
	}
}

func TestWasmSupersededFetchPreservesIndex(t *testing.T) {
	started, disconnected := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(started)
			<-r.Context().Done()
			close(disconnected)
		}
	}))
	t.Cleanup(server.Close)
	_, wp, inst := loadFixturePlugin(t, 1024, []string{serverHostPort(t, server)})
	rec := &recordingAPI{API: inst.API}
	require.NoError(t, wp.InitWithError(t.Context(), plugin.InitParams{API: rec, PluginDirectory: inst.PluginDirectory, BackgroundAllowed: true}))
	wp.queryCancelGrace = time.Second
	gen := wp.moduleGeneration.Load()
	oldCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	query := plugin.Query{SessionId: "typing", Id: "old", Search: "fetch " + server.URL + "/slow", Command: "copy-after-fetch"}
	old := startFixtureQuery(oldCtx, wp, query)
	awaitFixtureEvent(t, started)
	cancel()
	latest := startFixtureQuery(t.Context(), wp, plugin.Query{Id: "new", Search: "index-size"})
	awaitFixtureEvent(t, disconnected)
	stale := awaitFixtureEvent(t, old)
	require.ErrorIs(t, stale.err, context.Canceled)
	require.Empty(t, stale.response.Results)
	result := awaitFixtureEvent(t, latest)
	require.NoError(t, result.err)
	require.Len(t, result.response.Results, 1)
	require.Equal(t, "50000", result.response.Results[0].Title)
	require.Equal(t, gen, wp.moduleGeneration.Load())
	require.Empty(t, rec.copiedTexts)

	// The same post-fetch side effect is allowed for a live query.
	query.Search = "fetch " + server.URL + "/fast"
	_, err := wp.QueryWithError(t.Context(), query)
	require.NoError(t, err)
	require.Equal(t, []string{"fetch finished"}, rec.copiedTexts)
}

type queryCancelTestAPI struct {
	plugin.API
	onLog func(context.Context, string)
}

func (a *queryCancelTestAPI) Log(ctx context.Context, _ plugin.LogLevel, msg string) {
	a.onLog(ctx, msg)
}

// The guest records a cooperative exit in its own memory so a restarted guest cannot pass this test.
func TestWasmCooperativeCPUQueryPreservesIndex(t *testing.T) {
	_, wp, inst := loadFixturePlugin(t, 1024, nil)
	ctx := t.Context()
	entered := make(chan struct{})
	rec := &queryCancelTestAPI{inst.API, func(_ context.Context, msg string) {
		if msg == "entering CPU search" {
			close(entered)
		}
	}}
	require.NoError(t, wp.InitWithError(ctx, plugin.InitParams{API: rec, PluginDirectory: inst.PluginDirectory, BackgroundAllowed: true}))
	gen := wp.moduleGeneration.Load()
	// Verify the observed exit independently of scheduler jitter in race-enabled CI.
	wp.queryCancelGrace = time.Second
	oldCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	old := startFixtureQuery(oldCtx, wp, plugin.Query{Id: "old", Search: "observe-cancel", Command: "cooperative-prefix"})
	awaitFixtureEvent(t, entered)
	cancel()
	latest := startFixtureQuery(ctx, wp, plugin.Query{Id: "new", Search: "index-size"})
	stale := awaitFixtureEvent(t, old)
	require.ErrorIs(t, stale.err, context.Canceled)
	require.Empty(t, stale.response.Results)
	index := awaitFixtureEvent(t, latest)
	require.NoError(t, index.err)
	require.Len(t, index.response.Results, 1)
	require.Equal(t, "50000", index.response.Results[0].Title)
	require.Equal(t, gen, wp.moduleGeneration.Load())

	// A fresh CPU query must see a clear flag and finish its full search.
	live, err := wp.QueryWithError(ctx, plugin.Query{Id: "live", Search: "i", Command: "cooperative-prefix"})
	require.NoError(t, err)
	require.Len(t, live.Results, 1)
	require.Equal(t, "echo:i", live.Results[0].Title)
	stats, err := wp.QueryWithError(ctx, plugin.Query{Search: "cooperative-cancellations"})
	require.NoError(t, err)
	require.Len(t, stats.Results, 1)
	require.Equal(t, "1", stats.Results[0].Title)
}

func TestWasmSupersededSpinReleasesGate(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			_, wp, inst := loadFixturePlugin(t, 1024, nil)
			if cause == context.DeadlineExceeded {
				wp.queryCancelGrace = time.Hour // Scheduler deadlines must bypass the grace period.
			}
			entered := make(chan struct{})
			wp.setAPI(&queryCancelTestAPI{inst.API, func(_ context.Context, msg string) {
				if msg == "entering spin" {
					close(entered)
				}
			}})
			gen := wp.moduleGeneration.Load()
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			old := startFixtureQuery(ctx, wp, plugin.Query{Id: "old", Search: "spin"})
			awaitFixtureEvent(t, entered)
			cancel(cause)
			latest := startFixtureQuery(t.Context(), wp, plugin.Query{Id: "new", Search: "item"})
			require.ErrorIs(t, awaitFixtureEvent(t, old).err, context.Canceled)
			result := awaitFixtureEvent(t, latest)
			require.NoError(t, result.err)
			require.Len(t, result.response.Results, 1)
			require.Equal(t, "echo:item", result.response.Results[0].Title)
			require.Equal(t, gen+1, wp.moduleGeneration.Load())
		})
	}
}

func TestWasmRecoveryInitLifetime(t *testing.T) {
	for _, mode := range []string{"more-edits", "unload"} {
		t.Run(mode, func(t *testing.T) {
			host, wp, inst := loadFixturePlugin(t, 1024, nil)
			gen := wp.moduleGeneration.Load()
			require.NoError(t, wp.mod.Close(t.Context()))
			started := make(chan context.Context, 4)
			release := make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			var wire *guestRequestRecorder
			wp.setAPI(&queryCancelTestAPI{inst.API, func(ctx context.Context, msg string) {
				if msg == "test-fixture-wasm initialized" {
					// Capture actual guest entries after Init, even if a stale query makes no host calls.
					wire = &guestRequestRecorder{Function: wp.fnHandle, memory: wp.mod.Memory()}
					wp.fnHandle = wire
					started <- ctx
					select {
					case <-release:
					case <-ctx.Done():
					}
				}
			}})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			old := startFixtureQuery(ctx, wp, plugin.Query{SessionId: "typing", Id: "old", Search: "wait_for_stop"})
			initCtx := awaitFixtureEvent(t, started)
			require.Empty(t, util.GetContextSessionId(initCtx))
			require.Empty(t, util.GetContextQueryId(initCtx))
			_, bounded := initCtx.Deadline()
			require.True(t, bounded)
			cancel()
			if mode == "unload" {
				stopped := make(chan struct{})
				go func() { host.UnloadPlugin(context.Background(), inst.Metadata); close(stopped) }()
				awaitFixtureEvent(t, stopped)
				require.ErrorIs(t, initCtx.Err(), context.Canceled)
				require.Error(t, awaitFixtureEvent(t, old).err)
				require.Zero(t, host.InProcessMemoryBytes())
				return
			}
			middleCtx, cancelMiddle := context.WithCancel(t.Context())
			middle := startFixtureQuery(middleCtx, wp, plugin.Query{Id: "middle", Search: "wait_for_stop"})
			cancelMiddle()
			require.ErrorIs(t, awaitFixtureEvent(t, middle).err, context.Canceled)
			latest := startFixtureQuery(t.Context(), wp, plugin.Query{Id: "new", Search: "item"})
			require.NoError(t, initCtx.Err())
			unblock()
			require.ErrorIs(t, awaitFixtureEvent(t, old).err, context.Canceled)
			result := awaitFixtureEvent(t, latest)
			require.NoError(t, result.err)
			require.Len(t, result.response.Results, 1)
			require.Equal(t, "echo:item", result.response.Results[0].Title)
			require.Equal(t, gen+1, wp.moduleGeneration.Load())
			require.Empty(t, started, "only one replay of Init")
			require.Len(t, wire.requests, 1)
			require.Equal(t, "new", wire.requests[0].QueryId)
		})
	}
}

func TestWasmFixtureUsesSingleWoxAPIImport(t *testing.T) {
	_, wp, _ := loadFixturePlugin(t, 1024, nil)
	var woxImports []string
	for _, fn := range wp.compiled.ImportedFunctions() {
		mod, name, ok := fn.Import()
		if ok && mod == "wox" {
			woxImports = append(woxImports, name)
		}
	}
	require.Equal(t, []string{"wox_api"}, woxImports)
}

type graceExpireAfterReturn struct {
	api.Function
	cancel context.CancelFunc
}

func (f *graceExpireAfterReturn) Call(ctx context.Context, args ...uint64) ([]uint64, error) {
	res, err := f.Function.Call(ctx, args...)
	if err != nil {
		return res, err
	}
	f.cancel()
	<-ctx.Done()
	return res, nil
}

func TestWasmGraceExpiryAfterGuestReturnPreservesModule(t *testing.T) {
	_, wp, _ := loadFixturePlugin(t, 1024, nil)
	wp.queryCancelGrace = time.Millisecond
	gen := wp.moduleGeneration.Load()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	realHandle := wp.fnHandle
	wp.fnHandle = &graceExpireAfterReturn{Function: realHandle, cancel: cancel}
	_, err := wp.QueryWithError(ctx, plugin.Query{Id: "old", Search: "item"})
	require.ErrorIs(t, err, context.Canceled)
	wp.fnHandle = realHandle

	require.False(t, wp.mod.IsClosed())
	require.Equal(t, gen, wp.moduleGeneration.Load())

	next, err := wp.QueryWithError(t.Context(), plugin.Query{Id: "new", Search: "item"})
	require.NoError(t, err)
	require.Len(t, next.Results, 1)
	require.Equal(t, "echo:item", next.Results[0].Title)
	require.Equal(t, gen, wp.moduleGeneration.Load())
}

type cleanupCheckAPI struct {
	plugin.API
	closedArchive     bool
	releasedKeepAlive bool
	copied            bool
}

func (a *cleanupCheckAPI) CloseArchive(context.Context, plugin.CloseArchiveOption) plugin.CloseArchiveResult {
	a.closedArchive = true
	return plugin.CloseArchiveResult{Success: true}
}

func (a *cleanupCheckAPI) ReleaseKeepAlive(context.Context, plugin.ReleaseKeepAliveOption) plugin.ReleaseKeepAliveResult {
	a.releasedKeepAlive = true
	return plugin.ReleaseKeepAliveResult{Success: true}
}

func (a *cleanupCheckAPI) Copy(context.Context, plugin.CopyParams) {
	a.copied = true
}

func TestWasmSupersededQueryAllowsCleanupOnly(t *testing.T) {
	_, wp, inst := loadFixturePlugin(t, 1024, nil)
	checkAPI := &cleanupCheckAPI{API: inst.API}
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()

	wp.activeCall.Store(&activeGuestCall{
		ctx:     canceledCtx,
		api:     checkAPI,
		isQuery: true,
	})
	defer wp.activeCall.Store(nil)

	invoke := func(method string, params any) hostAPIResponse {
		reqBytes, err := json.Marshal(struct {
			Method string `json:"method"`
			Params any    `json:"params"`
		}{Method: method, Params: params})
		require.NoError(t, err)
		ptr, err := wp.guestAlloc(t.Context(), uint32(len(reqBytes)))
		require.NoError(t, err)
		defer wp.guestFree(ptr, uint32(len(reqBytes)))
		require.True(t, wp.mod.Memory().Write(ptr, reqBytes))

		packed := wp.handleWoxAPI(t.Context(), wp.mod, ptr, uint32(len(reqBytes)))
		resPtr, resLen := unpackPtrLen(packed)
		defer wp.guestFree(resPtr, resLen)
		raw, ok := wp.mod.Memory().Read(resPtr, resLen)
		require.True(t, ok)
		var resp hostAPIResponse
		require.NoError(t, json.Unmarshal(raw, &resp))
		return resp
	}

	require.Empty(t, invoke("CloseArchive", plugin.CloseArchiveOption{Handle: "h1"}).Error)
	require.Empty(t, invoke("ReleaseKeepAlive", plugin.ReleaseKeepAliveOption{LeaseID: "l1"}).Error)
	copyResp := invoke("Copy", plugin.CopyParams{Text: "blocked"})
	require.Contains(t, copyResp.Error, context.Canceled.Error())

	require.True(t, checkAPI.closedArchive)
	require.True(t, checkAPI.releasedKeepAlive)
	require.False(t, checkAPI.copied)
}
