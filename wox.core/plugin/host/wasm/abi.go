package wasm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/metrics"
	"sync/atomic"
	"time"

	"wox/plugin"
	"wox/util"

	"github.com/tetratelabs/wazero/api"
)

const (
	maxABIPayloadBytes  = 32 << 20 // 32 MiB
	recoveryInitTimeout = 15 * time.Second
)

type guestEnvelope struct {
	Method           string `json:"method"`
	SessionId        string `json:"sessionId,omitempty"`
	QueryId          string `json:"queryId,omitempty"`
	Params           any    `json:"params,omitempty"`
	QueryCancelProbe bool   `json:"queryCancelProbe,omitempty"`
}

type guestResponseEnvelope struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type hostAPIRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type hostAPIResponse struct {
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type activeGuestCall struct {
	ctx        context.Context
	api        plugin.API
	enterWasm  time.Time
	inHostCall bool
	isQuery    bool
}

func packPtrLen(ptr, length uint32) uint64 {
	return (uint64(ptr) << 32) | (uint64(length) & 0xffffffff)
}

func unpackPtrLen(packed uint64) (uint32, uint32) {
	return uint32(packed >> 32), uint32(packed & 0xffffffff)
}

func (p *WasmPlugin) instantiateWoxHostModule(ctx context.Context) error {
	b := p.runtime.NewHostModuleBuilder("wox")
	b.NewFunctionBuilder().WithGoModuleFunction(api.GoModuleFunc(func(callCtx context.Context, m api.Module, stack []uint64) {
		reqPtr := api.DecodeU32(stack[0])
		reqLen := api.DecodeU32(stack[1])
		// The query envelope advertises this scalar probe on the original ABI v1 import.
		if reqPtr == 0 && reqLen == 0 {
			stack[0] = p.queryCanceledFlag()
			return
		}
		stack[0] = p.handleWoxAPI(callCtx, m, reqPtr, reqLen)
	}), []api.ValueType{api.ValueTypeI32, api.ValueTypeI32}, []api.ValueType{api.ValueTypeI64}).Export("wox_api")
	_, err := b.Instantiate(ctx)
	return err
}

func (p *WasmPlugin) queryCanceledFlag() uint64 {
	if active := p.activeCall.Load(); active != nil && active.isQuery && active.ctx != nil && active.ctx.Err() != nil {
		return 1
	}
	return 0
}

func (p *WasmPlugin) handleWoxAPI(callCtx context.Context, m api.Module, reqPtr, reqLen uint32) uint64 {
	active := p.activeCall.Load()
	if active != nil && !active.enterWasm.IsZero() && !active.inHostCall {
		p.wasmCPUNanos.Add(time.Since(active.enterWasm).Nanoseconds())
		active.inHostCall = true
	}
	defer func() {
		if active != nil && active.inHostCall {
			active.enterWasm = time.Now()
			active.inHostCall = false
		}
	}()

	var resp hostAPIResponse
	apiCtx := callCtx
	if active != nil && active.ctx != nil {
		apiCtx = active.ctx
	}
	if reqLen > maxABIPayloadBytes {
		resp.Error = fmt.Sprintf("wox_api request exceeds %d bytes", maxABIPayloadBytes)
		return p.writeHostAPIResponse(callCtx, m, resp)
	}

	reqBytes, ok := m.Memory().Read(reqPtr, reqLen)
	if !ok {
		resp.Error = "invalid wox_api request pointer/length"
		return p.writeHostAPIResponse(callCtx, m, resp)
	}

	var req hostAPIRequest
	if err := json.Unmarshal(reqBytes, &req); err != nil {
		resp.Error = fmt.Sprintf("invalid wox_api request json: %v", err)
		return p.writeHostAPIResponse(callCtx, m, resp)
	}

	// During the grace period a superseded query may unwind and release host resources,
	// but must not start new host work or side effects.
	if active != nil && active.isQuery && apiCtx.Err() != nil {
		if req.Method != "CloseArchive" && req.Method != "ReleaseKeepAlive" && req.Method != "CancelHttpRequest" {
			resp.Error = apiCtx.Err().Error()
			return p.writeHostAPIResponse(callCtx, m, resp)
		}
		apiCtx = callCtx
	}

	var pluginAPI plugin.API
	if active != nil {
		pluginAPI = active.api
	}
	if pluginAPI == nil {
		pluginAPI = p.resolveAPI()
	}

	if result, err := p.dispatchAPI(apiCtx, pluginAPI, req); err != nil {
		resp.Error = err.Error()
	} else {
		resp.Result = result
	}
	if inst := plugin.GetPluginManager().GetPluginInstanceById(p.metadata.Id); inst != nil {
		inst.RecordABITransfer(uint64(reqLen))
	}
	return p.writeHostAPIResponse(callCtx, m, resp)
}

func readProcessTotalAllocBytes() uint64 {
	var sample [1]metrics.Sample
	sample[0].Name = "/gc/heap/allocs:bytes"
	metrics.Read(sample[:])
	if sample[0].Value.Kind() == metrics.KindUint64 {
		return sample[0].Value.Uint64()
	}
	return 0
}

var (
	activeGuestCalls  atomic.Int32
	guestOverlapEpoch atomic.Uint64
)

// beginExclusiveAllocWindow tracks whether a guest call ran without overlapping any other WASM
// plugin call, so process-wide Go heap-alloc deltas are never blamed on a concurrent plugin.
func beginExclusiveAllocWindow() func() (delta uint64, exclusive bool) {
	enteredConcurrent := activeGuestCalls.Add(1) > 1
	if enteredConcurrent {
		guestOverlapEpoch.Add(1)
	}
	startEpoch := guestOverlapEpoch.Load()
	beforeAlloc := readProcessTotalAllocBytes()
	return func() (uint64, bool) {
		afterAlloc := readProcessTotalAllocBytes()
		remaining := activeGuestCalls.Add(-1)
		exclusive := !enteredConcurrent && remaining == 0 && guestOverlapEpoch.Load() == startEpoch
		if !exclusive || afterAlloc <= beforeAlloc {
			return 0, exclusive
		}
		return afterAlloc - beforeAlloc, true
	}
}

// encodeHostAPIResponse applies the ABI limit to the escaped bytes sent to the guest.
func encodeHostAPIResponse(resp hostAPIResponse) []byte {
	if batch, ok := resp.Result.(plugin.HttpFetchBatchResult); ok && resp.Error == "" {
		if size := batchBodyBytes(batch); size >= batchChunkBytes {
			return encodeHTTPBatch(batch, size)
		}
	}
	var buf bytes.Buffer
	if ar, ok := resp.Result.(plugin.ReadNextArchiveEntryResult); ok {
		extra := len(ar.Data) + len(ar.DataBase64)
		if extra > 0 {
			buf.Grow(extra + extra/8 + 256)
		}
	}
	enc := json.NewEncoder(&buf)
	// Disable HTML escaping so SVG/HTML payloads do not expand <, >, & into 6-byte \u00xx escapes.
	enc.SetEscapeHTML(false)
	var data []byte
	if err := enc.Encode(resp); err != nil {
		data, _ = json.Marshal(hostAPIResponse{Error: fmt.Sprintf("failed to marshal wox_api response: %v", err)})
	} else {
		data = bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})
	}
	if len(data) > maxABIPayloadBytes {
		return oversizedResponse()
	}
	return data
}

func oversizedResponse() []byte {
	data, _ := json.Marshal(hostAPIResponse{Error: fmt.Sprintf("wox_api response exceeds %d bytes", maxABIPayloadBytes)})
	return data
}

func (p *WasmPlugin) writeHostAPIResponse(ctx context.Context, m api.Module, resp hostAPIResponse) uint64 {
	data := encodeHostAPIResponse(resp)
	if inst := plugin.GetPluginManager().GetPluginInstanceById(p.metadata.Id); inst != nil {
		inst.RecordABITransfer(uint64(len(data)))
	}
	allocFn := p.fnAlloc
	if allocFn == nil {
		return 0
	}
	res, err := allocFn.Call(ctx, uint64(len(data)))
	if err != nil || len(res) != 1 {
		return 0
	}
	ptr := uint32(res[0])
	if ptr == 0 && len(data) > 0 {
		return 0
	}
	if !m.Memory().Write(ptr, data) {
		return 0
	}
	return packPtrLen(ptr, uint32(len(data)))
}

func (p *WasmPlugin) callGuest(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return p.callGuestGeneration(ctx, method, params, 0)
}

// bindSubscription captures the module that supplied the callback ID. Core can already
// have copied a listener for delivery when recovery replaces the subscription list.
func (p *WasmPlugin) bindSubscription() func(context.Context, string, any) (json.RawMessage, error) {
	generation := p.moduleGeneration.Load()
	return func(ctx context.Context, method string, params any) (json.RawMessage, error) {
		return p.callGuestGeneration(ctx, method, params, generation)
	}
}

func (p *WasmPlugin) callGuestGeneration(ctx context.Context, method string, params any, generation uint64) (json.RawMessage, error) {
	return p.withCallGate(ctx, func(runCtx context.Context) (json.RawMessage, error) {
		if generation != 0 {
			// A callback owned by a dead module must not wake or initialize a replacement.
			if generation != p.moduleGeneration.Load() || !p.hasLiveModuleLocked() {
				return nil, context.Canceled
			}
		} else if err := p.ensureLiveModule(runCtx, method, nil); err != nil {
			return nil, err
		}
		return p.invokeGuestLocked(runCtx, runCtx, method, params)
	})
}

// Hold the gate across generation validation and use so delayed callbacks cannot reach a replacement.
func (p *WasmPlugin) withCallGate(ctx context.Context, run func(context.Context) (json.RawMessage, error)) (json.RawMessage, error) {
	if p.closed.Load() {
		return nil, context.Canceled
	}
	if ctx == nil {
		ctx = context.Background()
	}

	// Wait on the module gate in a context-aware select so superseded queries abort immediately.
	select {
	case p.callGate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.hostCtx.Done():
		return nil, context.Canceled
	}
	defer func() { <-p.callGate }()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.closed.Load() {
		return nil, context.Canceled
	}

	// Combine caller ctx with hostCtx so Stop/Unload interrupts active WASM immediately,
	// without imposing any artificial wall-clock timeout on long-running I/O or actions.
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	stopHostWatch := context.AfterFunc(p.hostCtx, cancelRun)
	defer stopHostWatch()

	return run(runCtx)
}

// invokeGuestLocked uses the same ABI checks and accounting for initial, recovered and ordinary calls.
func (p *WasmPlugin) invokeGuestLocked(runCtx, apiCtx context.Context, method string, params any) (json.RawMessage, error) {
	env := guestEnvelope{
		Method:           method,
		QueryCancelProbe: method == "query",
		SessionId:        util.GetContextSessionId(apiCtx),
		QueryId:          util.GetContextQueryId(apiCtx),
		Params:           params,
	}
	reqBytes, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal wasm request: %w", err)
	}
	if len(reqBytes) > maxABIPayloadBytes {
		return nil, fmt.Errorf("wasm request exceeds %d bytes", maxABIPayloadBytes)
	}

	// Alloc and free are guest exports too. Keep the query's API context until the last free returns.
	interactive := interactiveGuestCall(apiCtx, method, params)
	isUserTask := guestUserTask(method, interactive)
	callState := &activeGuestCall{
		ctx:     plugin.WithInteractiveUserTask(plugin.GuestCallbackContext(apiCtx, interactive), isUserTask),
		api:     p.resolveAPI(),
		isQuery: method == "query",
	}
	if isUserTask {
		if owner, ok := callState.api.(interface{ TrackGuestUserTask() func() }); ok {
			done := owner.TrackGuestUserTask()
			if done == nil {
				return nil, context.Canceled
			}
			defer done()
		}
	}
	p.activeCall.Store(callState)
	defer p.activeCall.Store(nil)

	reqPtr, err := p.guestAlloc(runCtx, uint32(len(reqBytes)))
	if err != nil {
		return nil, p.handleGuestFailure(runCtx, err)
	}
	if !p.mod.Memory().Write(reqPtr, reqBytes) {
		p.guestFree(reqPtr, uint32(len(reqBytes)))
		return nil, fmt.Errorf("failed to write request into wasm memory")
	}

	callState.enterWasm = time.Now()
	finishAllocWindow := beginExclusiveAllocWindow()
	res, err := p.fnHandle.Call(runCtx, uint64(reqPtr), uint64(len(reqBytes)))
	allocDelta, exclusiveAlloc := finishAllocWindow()
	if !callState.inHostCall && !callState.enterWasm.IsZero() {
		p.wasmCPUNanos.Add(time.Since(callState.enterWasm).Nanoseconds())
	}
	callState.enterWasm = time.Time{}
	var resLen uint32
	if err == nil && len(res) == 1 {
		_, resLen = unpackPtrLen(res[0])
	}
	if inst := plugin.GetPluginManager().GetPluginInstanceById(p.metadata.Id); inst != nil {
		if exclusiveAlloc && allocDelta > 0 {
			inst.RecordHostAlloc(allocDelta)
		}
		inst.RecordABITransfer(uint64(len(reqBytes)) + uint64(resLen))
	}
	mem := p.recordPeakMemory()
	const (
		wasmLogStepBytes       = 32 << 20
		hostAllocWarnThreshold = 64 << 20
	)
	prevLogged := p.loggedPeakMem.Load()
	if (exclusiveAlloc && allocDelta >= hostAllocWarnThreshold) || (mem >= wasmLogStepBytes && mem >= prevLogged+wasmLogStepBytes && p.loggedPeakMem.CompareAndSwap(prevLogged, mem)) {
		util.GetLogger().Info(apiCtx, fmt.Sprintf("wasm plugin %s (%s) resource spike: method=%s wasmMem=%.1fMB hostAllocDelta=%.1fMB", p.metadata.GetName(apiCtx), p.metadata.Id, method, float64(mem)/(1<<20), float64(allocDelta)/(1<<20)))
	}

	if err != nil {
		// Module may have been closed by WithCloseOnContextDone; free only if still open.
		p.guestFree(reqPtr, uint32(len(reqBytes)))
		return nil, p.handleGuestFailure(runCtx, err)
	}
	p.guestFree(reqPtr, uint32(len(reqBytes)))

	if len(res) != 1 {
		return nil, fmt.Errorf("unexpected wox_handle return count: %d", len(res))
	}
	resPtr, resLen := unpackPtrLen(res[0])
	defer p.guestFree(resPtr, resLen)

	if resLen > maxABIPayloadBytes {
		return nil, fmt.Errorf("wasm response exceeds %d bytes", maxABIPayloadBytes)
	}
	if resLen == 0 {
		return nil, nil
	}
	resBytes, ok := p.mod.Memory().Read(resPtr, resLen)
	if !ok {
		return nil, fmt.Errorf("failed to read wasm response memory")
	}
	// Copy out before defer frees guest buffer.
	rawCopy := append([]byte(nil), resBytes...)

	var resp guestResponseEnvelope
	if err := json.Unmarshal(rawCopy, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal wasm response: %w", err)
	}
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	return resp.Result, nil
}

// Match IPC task eligibility independently of permission prompts. A query can hold a lease
// but cannot prompt, and cleanup or background events cannot grant leases.
func guestUserTask(method string, interactive bool) bool {
	switch method {
	case "query", "onDeepLink", "onInvokePluginTool", "runWidgetAction":
		return true
	case "onPluginSettingChange":
		return false
	default:
		return interactive
	}
}

// Only dispatches initiated by a user action may open an optional permission prompt.
func interactiveGuestCall(ctx context.Context, method string, params any) bool {
	switch method {
	case "settingPageEvent", "action", "formAction", "glanceAction", "toolbarMsgAction", "hotkeyEvent", "onExecuteResultAction", "onSubmitResultActionForm":
		return true
	case "windowEvent":
		payload, _ := params.(map[string]any)
		return payload["Release"] != true
	case "toastMsgAction":
		payload, _ := params.(map[string]any)
		clicked, _ := payload["Invoke"].(bool)
		return clicked
	case "woxviewPreviewEvent":
		// Preview lifecycle events (show/hide) have an empty Handler and are not explicit user actions;
		// only control clicks carrying a non-empty Handler may trigger interactive permission prompts.
		if payload, ok := params.(map[string]any); ok {
			if ev, ok := payload["Event"].(plugin.WoxViewPreviewEvent); ok {
				return ev.Handler != ""
			}
		}
		return false
	case "onPluginSettingChange":
		return plugin.PluginSettingInteraction(ctx)
	default:
		return false
	}
}

// Only the caller holding callGate can replace or discard the module.
func (p *WasmPlugin) hasLiveModuleLocked() bool {
	return p.mod != nil && !p.mod.IsClosed() && !p.tainted.Load()
}

// A successful recovery may outlive the caller that acquired the gate.
func (p *WasmPlugin) ensureLiveModule(callerCtx context.Context, method string, timing *wasmQueryTiming) error {
	if p.hasLiveModuleLocked() {
		return nil
	}
	if method == "onUnload" {
		return context.Canceled
	}

	ctx := callerCtx
	if method != "init" {
		// Replacement and replay are one plugin-lifetime operation, even if its triggering edit expires.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(p.hostCtx, recoveryInitTimeout)
		defer cancel()
	}
	p.releaseGuestResources()
	// The host and its API outlive the guest. Drop subscriptions before Init can
	// register different listeners, including several for the same event.
	subscriptions, _ := p.resolveAPI().(interface{ ResetRuntimeSubscriptions(context.Context) })
	if subscriptions != nil {
		subscriptions.ResetRuntimeSubscriptions(ctx)
	}
	p.modMu.Lock()
	if p.closed.Load() {
		p.modMu.Unlock()
		return context.Canceled
	}
	p.closeGuestLocked()
	err := p.instantiateGuestLocked(ctx)
	p.modMu.Unlock()
	if err != nil {
		return err
	}
	if timing != nil {
		timing.rebuilds++
	}
	if method != "init" {
		if initParams, ok := p.lastInitParams.Load().(*plugin.InitParams); ok && initParams != nil {
			var initStart time.Time
			if timing != nil {
				initStart = time.Now()
			}
			_, err := p.invokeGuestLocked(ctx, ctx, "init", wasmInitPayload(*initParams))
			if timing != nil {
				timing.recoveryInit = time.Since(initStart)
			}
			if err != nil {
				if subscriptions != nil {
					subscriptions.ResetRuntimeSubscriptions(ctx)
				}
				if !p.tainted.Load() {
					err = p.handleGuestFailure(ctx, err)
				}
				return fmt.Errorf("failed to re-initialize recovered wasm instance: %w", err)
			}
		}
	}
	return callerCtx.Err()
}

func (p *WasmPlugin) guestAlloc(ctx context.Context, size uint32) (uint32, error) {
	if size == 0 {
		return 0, nil
	}
	res, err := p.fnAlloc.Call(ctx, uint64(size))
	if err != nil {
		return 0, err
	}
	if len(res) != 1 || res[0] == 0 {
		return 0, fmt.Errorf("wasm wox_alloc(%d) returned null", size)
	}
	return uint32(res[0]), nil
}

func (p *WasmPlugin) guestFree(ptr, size uint32) {
	if ptr == 0 || size == 0 || p.mod == nil || p.mod.IsClosed() || p.fnFree == nil {
		return
	}
	// Use hostCtx instead of the per-query context so grace-period expiry after
	// wox_handle returns cannot close a healthy module inside wox_free.
	freeCtx := p.hostCtx
	if freeCtx == nil {
		freeCtx = context.Background()
	}
	_, _ = p.fnFree.Call(freeCtx, uint64(ptr), uint64(size))
}

// releaseGuestResources only targets the API bound to this host, never a later installation.
func (p *WasmPlugin) releaseGuestResources() {
	p.apiMu.RLock()
	owner, _ := p.api.(interface{ ReleaseGuestResources() })
	p.apiMu.RUnlock()
	if owner != nil {
		owner.ReleaseGuestResources()
	}
}

func (p *WasmPlugin) handleGuestFailure(callerCtx context.Context, err error) error {
	p.tainted.Store(true)
	p.releaseGuestResources()
	p.selectionPaths.Clear()
	p.modMu.Lock()
	p.closeGuestLocked()
	p.modMu.Unlock()

	stderrMsg := p.stderr.takeString()
	if stderrMsg != "" {
		util.GetLogger().Error(callerCtx, fmt.Sprintf("wasm plugin %s stderr: %s", p.metadata.Id, stderrMsg))
	}
	if callerCtx.Err() != nil {
		return callerCtx.Err()
	}
	if stderrMsg != "" {
		return fmt.Errorf("%w (stderr: %s)", err, stderrMsg)
	}
	return err
}
