package wasm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"wox/plugin"
	"wox/plugin/plugintest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tetratelabs/wazero"
)

func TestResolveSafeEntryPath(t *testing.T) {
	dir := t.TempDir()
	path, err := resolveSafeEntryPath(dir, "plugin.wasm")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "plugin.wasm"), path)

	for _, bad := range []string{"", " ", "../outside.wasm", "/abs/plugin.wasm", "sub/../../outside.wasm"} {
		_, err := resolveSafeEntryPath(dir, bad)
		assert.Error(t, err, bad)
	}
}

func TestStderrRingBoundsOutput(t *testing.T) {
	ring := newStderrRing(16)
	ring.write([]byte("0123456789"))
	ring.write([]byte("abcdefghij"))
	out := ring.takeString()
	assert.True(t, strings.HasPrefix(out, "...(truncated) "))
	assert.True(t, strings.HasSuffix(out, "abcdefghij"))
	assert.Empty(t, ring.takeString())
}

// buildMinimalWasm builds a valid WASM binary exporting memory, wox_abi_version, wox_alloc, wox_free, wox_handle.
func buildMinimalWasm(abiVersion uint32, omitHandle bool) []byte {
	// WASM header: \x00asm\x01\x00\x00\x00
	var out []byte
	out = append(out, 0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00)

	// Type section (1):
	// type 0: () -> i32
	// type 1: (i32) -> i32
	// type 2: (i32, i32) -> ()
	// type 3: (i32, i32) -> i64
	typeSec := []byte{
		4,
		0x60, 0, 1, 0x7f,
		0x60, 1, 0x7f, 1, 0x7f,
		0x60, 2, 0x7f, 0x7f, 0,
		0x60, 2, 0x7f, 0x7f, 1, 0x7e,
	}
	out = appendSection(out, 1, typeSec)

	// Function section (3): 4 funcs with types 0, 1, 2, 3
	out = appendSection(out, 3, []byte{4, 0, 1, 2, 3})

	// Memory section (5): 1 memory min=1 page
	out = appendSection(out, 5, []byte{1, 0x00, 1})

	// Export section (7)
	var exp []byte
	count := byte(5)
	if omitHandle {
		count = 4
	}
	exp = append(exp, count)
	exp = appendExport(exp, "memory", 2, 0)
	exp = appendExport(exp, "wox_abi_version", 0, 0)
	exp = appendExport(exp, "wox_alloc", 0, 1)
	exp = appendExport(exp, "wox_free", 0, 2)
	if !omitHandle {
		exp = appendExport(exp, "wox_handle", 0, 3)
	}
	out = appendSection(out, 7, exp)

	// Code section (10):
	// fn 0: i32.const abiVersion; end
	// fn 1: i32.const 1024; end
	// fn 2: end
	// fn 3: i64.const 0; end
	fn0 := []byte{0, 0x41, byte(abiVersion & 0x7f), 0x0b}
	fn1 := []byte{0, 0x41, 0x80, 0x08, 0x0b}
	fn2 := []byte{0, 0x0b}
	fn3 := []byte{0, 0x42, 0x00, 0x0b}
	var code []byte
	code = append(code, 4)
	for _, fn := range [][]byte{fn0, fn1, fn2, fn3} {
		code = append(code, byte(len(fn)))
		code = append(code, fn...)
	}
	out = appendSection(out, 10, code)
	return out
}

func appendSection(dst []byte, id byte, payload []byte) []byte {
	dst = append(dst, id)
	dst = appendULEB(dst, uint32(len(payload)))
	return append(dst, payload...)
}

func appendExport(dst []byte, name string, kind byte, idx byte) []byte {
	dst = appendULEB(dst, uint32(len(name)))
	dst = append(dst, name...)
	return append(dst, kind, idx)
}

func appendULEB(dst []byte, v uint32) []byte {
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		dst = append(dst, b)
		if v == 0 {
			break
		}
	}
	return dst
}

func TestWasmHostABIValidationAndLifecycle(t *testing.T) {
	initTestWoxDirs(t)
	ctx := context.Background()
	dir := t.TempDir()

	// Bad ABI version rejected
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bad_abi.wasm"), buildMinimalWasm(2, false), 0o600))
	host := newWasmHost().(*WasmHost)
	require.NoError(t, host.Start(ctx))
	assert.True(t, host.IsStarted(ctx))
	assert.Equal(t, plugin.RuntimeHostStatusRunning, host.RuntimeStatus(ctx).StatusCode)

	_, err := host.LoadPlugin(ctx, plugin.Metadata{Id: "p1", Runtime: "WASM", Entry: "bad_abi.wasm"}, dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported wox ABI version 2")
	assert.Zero(t, host.InProcessMemoryBytes())

	// Missing wox_handle rejected
	require.NoError(t, os.WriteFile(filepath.Join(dir, "missing_export.wasm"), buildMinimalWasm(1, true), 0o600))
	_, err = host.LoadPlugin(ctx, plugin.Metadata{Id: "p2", Runtime: "WASM", Entry: "missing_export.wasm"}, dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing required ABI exports")

	// Valid minimal module loads, reports memory, and frees on unload
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ok.wasm"), buildMinimalWasm(1, false), 0o600))
	p, err := host.LoadPlugin(ctx, plugin.Metadata{Id: "p3", Runtime: "WASM", Entry: "ok.wasm"}, dir)
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.EqualValues(t, 65536, host.InProcessMemoryBytes())

	host.UnloadPlugin(ctx, plugin.Metadata{Id: "p3"})
	assert.False(t, host.IsStarted(ctx))
	assert.Zero(t, host.InProcessMemoryBytes())
}

func TestDispatchAPIHandlesUnknownMethodAndStubAPI(t *testing.T) {
	wp := &WasmPlugin{metadata: plugin.Metadata{Id: "p"}}
	_, err := wp.dispatchAPI(context.Background(), plugintest.StubAPI{}, hostAPIRequest{Method: "DoesNotExist"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown wox_api method")

	res, err := wp.dispatchAPI(context.Background(), plugintest.StubAPI{}, hostAPIRequest{
		Method: "MatchStrings",
		Params: json.RawMessage(`{"Query":"a","Candidates":["a","b"],"ExtraFutureField":123}`),
	})
	require.NoError(t, err)
	_, ok := res.(plugin.MatchStringsResult)
	assert.True(t, ok)
}

func TestExclusiveAllocWindowDetectsConcurrentOverlap(t *testing.T) {
	// 1. Solo call is exclusive.
	endSolo := beginExclusiveAllocWindow()
	_, exclusive := endSolo()
	assert.True(t, exclusive)

	// 2. Nested overlap: neither A nor B is exclusive.
	endA := beginExclusiveAllocWindow()
	endB := beginExclusiveAllocWindow()
	deltaB, exB := endB()
	deltaA, exA := endA()
	assert.False(t, exB)
	assert.Zero(t, deltaB)
	assert.False(t, exA)
	assert.Zero(t, deltaA)

	// 3. Staggered overlap: A starts, B starts, A ends, B ends -> neither is exclusive.
	endA2 := beginExclusiveAllocWindow()
	endB2 := beginExclusiveAllocWindow()
	deltaA2, exA2 := endA2()
	deltaB2, exB2 := endB2()
	assert.False(t, exA2)
	assert.Zero(t, deltaA2)
	assert.False(t, exB2)
	assert.Zero(t, deltaB2)

	// 4. Subsequent solo call recovers exclusive attribution cleanly.
	endSoloAfter := beginExclusiveAllocWindow()
	_, exclusiveAfter := endSoloAfter()
	assert.True(t, exclusiveAfter)
}

type spyCompiledModule struct {
	wazero.CompiledModule
	closed atomic.Int32
}

func (s *spyCompiledModule) Close(ctx context.Context) error {
	s.closed.Add(1)
	return s.CompiledModule.Close(ctx)
}

// TestWasmHostClosesCompiledModuleAndCoalescesReclaim verifies that stopping a WASM plugin
// releases its compiled module from the shared compilation cache and coalesces consecutive
// small-plugin exits into one debounced memory reclaim.
func TestWasmHostClosesCompiledModuleAndCoalescesReclaim(t *testing.T) {
	initTestWoxDirs(t)
	ctx := context.Background()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ok.wasm"), buildMinimalWasm(1, false), 0o600))

	cache, err := wazero.NewCompilationCacheWithDir(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = cache.Close(context.Background()) })

	var reclaimCount atomic.Int32
	reclaimed := make(chan struct{}, 4)

	wasmReclaimMu.Lock()
	origFunc := wasmReclaimFunc
	origDelay := wasmReclaimDelay
	if wasmReclaimTimer != nil {
		wasmReclaimTimer.Stop()
		wasmReclaimTimer = nil
	}
	wasmReclaimFunc = func() {
		reclaimCount.Add(1)
		select {
		case reclaimed <- struct{}{}:
		default:
		}
	}
	wasmReclaimDelay = 30 * time.Millisecond
	wasmReclaimMu.Unlock()
	t.Cleanup(func() {
		wasmReclaimMu.Lock()
		if wasmReclaimTimer != nil {
			wasmReclaimTimer.Stop()
			wasmReclaimTimer = nil
		}
		wasmReclaimFunc = origFunc
		wasmReclaimDelay = origDelay
		wasmReclaimMu.Unlock()
	})

	loadAndWrap := func(id string) (*WasmHost, *WasmPlugin, *spyCompiledModule) {
		host := &WasmHost{maxMemoryPages: defaultMaxMemoryPages, compileCache: cache}
		require.NoError(t, host.Start(ctx))
		loaded, loadErr := host.LoadPlugin(ctx, plugin.Metadata{Id: id, Runtime: "WASM", Entry: "ok.wasm"}, dir)
		require.NoError(t, loadErr)
		wp := loaded.(*WasmPlugin)
		spy := &spyCompiledModule{CompiledModule: wp.compiled}
		wp.compiled = spy
		return host, wp, spy
	}

	host1, wp1, spy1 := loadAndWrap("p-sched-1")
	host2, wp2, spy2 := loadAndWrap("p-sched-2")

	host1.Stop(ctx)
	host2.Stop(ctx)

	assert.Equal(t, int32(1), spy1.closed.Load())
	assert.Equal(t, int32(1), spy2.closed.Load())
	assert.Nil(t, wp1.compiled)
	assert.Nil(t, wp1.runtime)
	assert.Nil(t, wp2.compiled)
	assert.Nil(t, wp2.runtime)

	select {
	case <-reclaimed:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for debounced WASM memory reclaim")
	}
	time.Sleep(60 * time.Millisecond)
	assert.Equal(t, int32(1), reclaimCount.Load(), "consecutive exits should coalesce into one reclaim")

	// Reloading through the default per-plugin disk-backed cache creates an owned cache
	// and closes it on Stop so the wazevo engine does not retain dead compiled modules.
	host3 := newWasmHost().(*WasmHost)
	require.NoError(t, host3.Start(ctx))
	loaded3, err := host3.LoadPlugin(ctx, plugin.Metadata{Id: "p-sched-3", Runtime: "WASM", Entry: "ok.wasm"}, dir)
	require.NoError(t, err)
	wp3 := loaded3.(*WasmPlugin)
	require.NotNil(t, wp3.ownedCompileCache)
	spy3 := &spyCompiledModule{CompiledModule: wp3.compiled}
	wp3.compiled = spy3
	host3.Stop(ctx)
	assert.Equal(t, int32(1), spy3.closed.Load())
	assert.Nil(t, wp3.compiled)
	assert.Nil(t, wp3.ownedCompileCache)
}

// TestRustSDKMethodCoverage checks dispatch names and the documented exceptions in both directions.
// Runtime fixture tests cover the payloads and semantics that a source-level inventory cannot verify.
func TestRustSDKMethodCoverage(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		return string(data)
	}
	names := func(source, pattern string) map[string]bool {
		methods := make(map[string]bool)
		for _, match := range regexp.MustCompile(pattern).FindAllStringSubmatch(source, -1) {
			methods[match[1]] = true
		}
		return methods
	}
	sdk := filepath.Join("..", "..", "..", "..", "wox.plugin.rust", "src")
	toCore := names(read(filepath.Join(sdk, "api.rs")), `\.(?:invoke|window_op)(?:::[^()]+)?\(\s*"([A-Z]\w+)"`)
	// Page calls live alongside the document registry. Rust groups related callbacks in one match arm.
	for method := range names(read(filepath.Join(sdk, "setting_page.rs")), `request\(\s*"([A-Z]\w+)"`) {
		toCore[method] = true
	}
	abi := read(filepath.Join(sdk, "abi.rs"))
	toGuest := make(map[string]bool)
	arms := regexp.MustCompile(`(?m)^\s*"\w+"(?:\s*\|\s*"\w+")*\s*=>`)
	for _, arm := range arms.FindAllString(abi, -1) {
		for method := range names(arm, `"([a-z]\w+)"`) {
			toGuest[method] = true
		}
	}
	hostAPI := make(map[string]bool)
	for method := range apiHandlers {
		hostAPI[method] = true
	}
	var host strings.Builder
	host.WriteString(read(filepath.Join("..", "..", "setting_page.go")))
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, file := range files {
		if !strings.HasSuffix(file, "_test.go") {
			host.WriteString(read(file))
		}
	}
	callbacks := names(host.String(), `\b(?:callGuest(?:Generation)?|call|invokeGuestLocked)\([^"\n]+?"(\w+)"`)
	for _, line := range strings.Split(read(filepath.Join("..", "README.md")), "\n") {
		var sdkMethods map[string]bool
		switch {
		case strings.HasPrefix(line, "| To Core |"):
			sdkMethods = toCore
		case strings.HasPrefix(line, "| To guest |"):
			sdkMethods = toGuest
		default:
			continue
		}
		for method := range names(line, "`(\\w+)`") {
			require.False(t, sdkMethods[method], "remove %s from the SDK exception table", method)
			sdkMethods[method] = true
		}
	}
	require.Equal(t, hostAPI, toCore, "WASM API methods differ from Rust calls and documented exceptions")
	require.Equal(t, callbacks, toGuest, "WASM callbacks differ from Rust handlers and documented exceptions")
}
