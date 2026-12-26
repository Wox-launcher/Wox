package wasm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wox/common/widget"
	"wox/plugin"
	"wox/util"
	"wox/util/selection"
	"wox/util/timetracking"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// WasmPlugin adapts a single wazero module instance to Wox's Plugin and host proxy interfaces.
type WasmPlugin struct {
	metadata          plugin.Metadata
	pluginDirectory   string
	host              *WasmHost
	hostCtx           context.Context
	runtime           wazero.Runtime
	compiled          wazero.CompiledModule
	ownedCompileCache wazero.CompilationCache
	stderr            *stderrRing

	apiMu          sync.RWMutex
	api            plugin.API
	lastInitParams atomic.Value // *plugin.InitParams

	callGate         chan struct{}
	queryCancelGrace time.Duration
	activeCall       atomic.Pointer[activeGuestCall]
	// Guest callback IDs can be reused by the next module. Core may bind result actions outside callGate.
	moduleGeneration   atomic.Uint64
	nextPreviewBinding uint64 // Assigned under callGate, including repeated queries with identical IDs.

	modMu    sync.RWMutex
	memory   guestMemory
	mod      api.Module
	fnAlloc  api.Function
	fnFree   api.Function
	fnHandle api.Function

	closed        atomic.Bool
	tainted       atomic.Bool
	wasmCPUNanos  atomic.Int64
	peakMemBytes  atomic.Uint64
	loggedPeakMem atomic.Uint64

	selectionPaths *util.HashMap[string, []string]
}

func (p *WasmPlugin) setAPI(api plugin.API) {
	p.apiMu.Lock()
	p.api = api
	p.apiMu.Unlock()
}

func (p *WasmPlugin) resolveAPI() plugin.API {
	p.apiMu.RLock()
	a := p.api
	p.apiMu.RUnlock()
	if a != nil {
		return a
	}
	if inst := plugin.GetPluginManager().GetPluginInstanceById(p.metadata.Id); inst != nil {
		return inst.API
	}
	return nil
}

func (p *WasmPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	if err := p.InitWithError(ctx, initParams); err != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("wasm plugin init failed: %v", err))
	}
}

func (p *WasmPlugin) InitWithError(ctx context.Context, initParams plugin.InitParams) error {
	if initParams.API != nil {
		p.setAPI(initParams.API)
	}
	copied := initParams
	copied.API = nil
	copied.ConvertIcon = nil
	p.lastInitParams.Store(&copied)

	_, err := p.callGuest(ctx, "init", wasmInitPayload(initParams))
	return err
}

func wasmInitPayload(params plugin.InitParams) map[string]any {
	return map[string]any{
		"PluginDirectory":   params.PluginDirectory,
		"BackgroundAllowed": params.BackgroundAllowed,
		"Platform":          util.GetCurrentPlatform(),
	}
}

func (p *WasmPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	resp, err := p.QueryWithError(ctx, query)
	if ctx.Err() != nil {
		return plugin.QueryResponse{}
	}
	if err != nil {
		return plugin.QueryResponse{
			QueryFailed: true,
			Results:     []plugin.QueryResult{plugin.GetPluginManager().GetResultForFailedQuery(ctx, p.metadata, query, err)},
		}
	}
	return resp
}

func (p *WasmPlugin) selectionKey(sessionID, queryID string) string {
	return sessionID + "\x00" + queryID
}

func (p *WasmPlugin) attachQuerySelectionPaths(ctx context.Context) context.Context {
	if p.selectionPaths == nil {
		return ctx
	}
	if paths, ok := p.selectionPaths.Load(p.selectionKey(util.GetContextSessionId(ctx), util.GetContextQueryId(ctx))); ok && len(paths) > 0 {
		return plugin.WithTransientReadPaths(ctx, paths)
	}
	return ctx
}

func (p *WasmPlugin) QueryWithError(ctx context.Context, query plugin.Query) (plugin.QueryResponse, error) {
	tracker := timetracking.New("wasm_query")
	if !tracker.Enabled() {
		return p.queryWithTiming(ctx, query, nil)
	}
	var timing wasmQueryTiming
	response, err := p.queryWithTiming(ctx, query, &timing)
	tracker.SetRawString("pluginId", p.metadata.Id)
	tracker.SetRawString("queryId", query.Id)
	tracker.SetRawString("sessionId", query.SessionId)
	tracker.SetInt64("queueUs", timing.queueWait.Microseconds())
	tracker.SetBool("enteredGate", timing.enteredGate)
	tracker.SetInt("rebuilds", timing.rebuilds)
	tracker.SetInt64("recoveryInitUs", timing.recoveryInit.Microseconds())
	tracker.SetBool("canceled", ctx.Err() != nil)
	tracker.Log(ctx)
	return response, err
}

// Each query owns its timings, including superseded queries that only waited for the gate.
type wasmQueryTiming struct {
	queueWait    time.Duration
	enteredGate  bool
	rebuilds     int
	recoveryInit time.Duration
}

// queryWithTiming runs the same query path for ordinary calls and latency benchmarks.
func (p *WasmPlugin) queryWithTiming(ctx context.Context, query plugin.Query, timing *wasmQueryTiming) (plugin.QueryResponse, error) {
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, query.SessionId), query.Id)
	var paths []string
	if query.Type == plugin.QueryTypeSelection {
		if len(query.Selection.FilePaths) > 0 {
			paths = append(paths, query.Selection.FilePaths...)
		} else if query.Selection.Type == selection.SelectionTypeText {
			candidate := strings.TrimSpace(query.Selection.Text)
			if filepath.IsAbs(candidate) {
				paths = append(paths, candidate)
			}
		}
		if len(paths) > 0 {
			ctx = plugin.WithTransientReadPaths(ctx, paths)
		}
	}
	payload := map[string]any{
		"Id":             query.Id,
		"SessionId":      query.SessionId,
		"Type":           query.Type,
		"RawQuery":       query.RawQuery,
		"TriggerKeyword": query.TriggerKeyword,
		"Command":        query.Command,
		"Search":         query.Search,
		"Selection":      query.Selection,
		"Env":            query.Env,
		"Refinements":    query.Refinements,
		"QueryHint":      query.QueryHint,
		"ContextData":    query.ContextData,
	}

	var previewHost *wasmPreviewHost
	var queuedAt time.Time
	if timing != nil {
		queuedAt = time.Now()
	}
	raw, err := p.withCallGate(ctx, func(runCtx context.Context) (json.RawMessage, error) {
		if timing != nil {
			timing.queueWait = time.Since(queuedAt)
			timing.enteredGate = true
		}
		if err := p.ensureLiveModule(runCtx, "query", timing); err != nil {
			return nil, err
		}
		// The UI may install the returned preview after another query has recovered the guest.
		p.nextPreviewBinding++
		previewHost = &wasmPreviewHost{plugin: p, generation: p.moduleGeneration.Load(), sessionID: query.SessionId, queryID: query.Id, binding: p.nextPreviewBinding}
		payload["PreviewBindingId"] = previewHost.binding
		if len(paths) > 0 {
			p.selectionPaths.Store(p.selectionKey(query.SessionId, query.Id), paths)
		}
		// Recovery can happen while a query waits for the gate. Bind eviction to the module that actually runs it.
		if register, managed := plugin.QueryResultLifetime(ctx); managed {
			release := previewHost.releaseQuery
			defer register(p.host, func() {
				util.Go(util.NewTraceContext(), "release wasm query callbacks", func() {
					_ = release(context.Background())
				})
			})
		}
		return p.invokeQueryLocked(runCtx, payload)
	})
	if timing != nil && !timing.enteredGate {
		timing.queueWait = time.Since(queuedAt)
	}
	if err != nil {
		if ctx.Err() == nil {
			util.GetLogger().Error(ctx, fmt.Sprintf("wasm plugin query failed: %v", err))
		}
		return plugin.QueryResponse{}, err
	}

	var response plugin.QueryResponse
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &response); err != nil {
			return plugin.QueryResponse{}, fmt.Errorf("failed to unmarshal wasm query response: %w", err)
		}
		for i := range response.Results {
			previewHost.bindRow(&response.Results[i].Preview)
		}
		if response.PluginPreview != nil {
			response.PluginPreview.HostCallbacks = previewHost
		}
	}
	return response, nil
}

// invokeQueryLocked gives canceled host I/O time to unwind before wazero closes the guest.
func (p *WasmPlugin) invokeQueryLocked(queryCtx context.Context, payload any) (json.RawMessage, error) {
	if err := queryCtx.Err(); err != nil {
		return nil, err
	}
	guestCtx, cancelGuest := context.WithCancel(p.hostCtx)
	defer cancelGuest()
	stopWatch := context.AfterFunc(queryCtx, func() {
		if p.queryCancelGrace > 0 && !errors.Is(context.Cause(queryCtx), context.DeadlineExceeded) {
			timer := time.NewTimer(p.queryCancelGrace)
			defer timer.Stop()
			select {
			case <-guestCtx.Done():
				return
			case <-timer.C:
			}
		}
		cancelGuest()
	})
	defer stopWatch()

	raw, err := p.invokeGuestLocked(guestCtx, queryCtx, "query", payload)
	if queryCtx.Err() != nil {
		return nil, queryCtx.Err()
	}
	return raw, err
}

func (p *WasmPlugin) CreateActionProxy(actionId string) func(context.Context, plugin.ActionContext) {
	call := p.bindSubscription()
	return func(ctx context.Context, actionContext plugin.ActionContext) {
		ctx = p.attachQuerySelectionPaths(ctx)
		_, err := call(ctx, "action", map[string]any{
			"HostCallbackId": actionContext.HostCallbackId,
			"ResultId":       actionContext.ResultId,
			"ActionId":       actionId,
			"ResultActionId": actionContext.ResultActionId,
			"ContextData":    actionContext.ContextData,
		})
		if err != nil {
			actionContext.ReportDispatchError(err)
			util.GetLogger().Error(ctx, fmt.Sprintf("wasm plugin action failed: %v", err))
		}
	}
}

func (p *WasmPlugin) CreateFormActionProxy(actionId string) func(context.Context, plugin.FormActionContext) {
	call := p.bindSubscription()
	return func(ctx context.Context, actionContext plugin.FormActionContext) {
		ctx = p.attachQuerySelectionPaths(ctx)
		_, err := call(ctx, "formAction", map[string]any{
			"HostCallbackId": actionContext.HostCallbackId,
			"ResultId":       actionContext.ResultId,
			"ActionId":       actionId,
			"ResultActionId": actionContext.ResultActionId,
			"ContextData":    actionContext.ContextData,
			"Values":         actionContext.Values,
		})
		if err != nil {
			actionContext.ReportDispatchError(err)
			util.GetLogger().Error(ctx, fmt.Sprintf("wasm plugin form action failed: %v", err))
		}
	}
}

func (p *WasmPlugin) CreateToolbarMsgActionProxy(actionId string) func(context.Context, plugin.ToolbarMsgActionContext) {
	return p.CreateManagedToolbarMsgActionProxy(actionId, "")
}

func (p *WasmPlugin) CreateManagedToolbarMsgActionProxy(actionId, snapshotId string) func(context.Context, plugin.ToolbarMsgActionContext) {
	call := p.bindSubscription()
	return func(ctx context.Context, actionContext plugin.ToolbarMsgActionContext) {
		_, err := call(ctx, "toolbarMsgAction", map[string]any{
			"ToolbarMsgId":       actionContext.ToolbarMsgId,
			"ActionId":           actionId,
			"ToolbarMsgActionId": actionContext.ToolbarMsgActionId,
			"HostSnapshotId":     snapshotId,
			"ContextData":        actionContext.ContextData,
		})
		if err != nil {
			util.GetLogger().Error(ctx, fmt.Sprintf("wasm plugin toolbar msg action failed: %v", err))
		}
	}
}

type previewState uint32

const (
	previewPending previewState = iota
	previewInstalled
	previewDiscarded
)

// wasmPreviewHost carries the originating module across UI installation, hide and release.
type wasmPreviewHost struct {
	plugin             *WasmPlugin
	generation         uint64
	sessionID, queryID string
	binding            uint64
	state              atomic.Uint32
}

// RetainPluginPreview rejects a candidate whose query was evicted before UI installation.
func (h *wasmPreviewHost) RetainPluginPreview() bool {
	return h.state.CompareAndSwap(uint32(previewPending), uint32(previewInstalled))
}

func (h *wasmPreviewHost) bindRow(preview *plugin.WoxPreview) {
	if preview != nil && preview.WoxViewID != "" {
		preview.HostCallbacks = h
	}
}

func (p *WasmPlugin) DispatchWoxViewPreviewEvent(ctx context.Context, resultID, documentID string, event plugin.WoxViewPreviewEvent) error {
	// Result-row previews use the ordinary query result proxy.
	return (&wasmPreviewHost{plugin: p}).DispatchWoxViewPreviewEvent(ctx, resultID, documentID, event)
}

func (h *wasmPreviewHost) DispatchWoxViewPreviewEvent(ctx context.Context, resultID, documentID string, event plugin.WoxViewPreviewEvent) error {
	if h.binding != 0 {
		ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, h.sessionID), h.queryID)
	}
	_, err := h.plugin.callGuestGeneration(ctx, "woxviewPreviewEvent", map[string]any{
		"PreviewBindingId": h.binding,
		"ResultId":         resultID,
		"DocumentID":       documentID,
		"Event":            event,
	}, h.generation)
	return err
}

func (h *wasmPreviewHost) ReleasePluginPreview(ctx context.Context, resultID, documentID string) error {
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, h.sessionID), h.queryID)
	_, err := h.plugin.callGuestGeneration(ctx, "releasePluginPreview", map[string]any{
		"PreviewBindingId": h.binding,
		"ResultId":         resultID,
		"DocumentID":       documentID,
	}, h.generation)
	return err
}

// releaseQuery must never wake a replacement or discard an installed plugin preview awaiting hide.
func (h *wasmPreviewHost) releaseQuery(ctx context.Context) error {
	p := h.plugin
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, h.sessionID), h.queryID)
	_, err := p.withCallGate(ctx, func(runCtx context.Context) (json.RawMessage, error) {
		if p.moduleGeneration.Load() != h.generation {
			return nil, nil
		}
		p.selectionPaths.Delete(p.selectionKey(h.sessionID, h.queryID))
		if !p.hasLiveModuleLocked() {
			return nil, nil
		}
		params := map[string]any{"SessionId": h.sessionID, "QueryId": h.queryID}
		if h.binding != 0 && h.state.CompareAndSwap(uint32(previewPending), uint32(previewDiscarded)) {
			params["DiscardPreviewBindingId"] = h.binding
		}
		return p.invokeGuestLocked(runCtx, runCtx, "releaseQueryResults", params)
	})
	return err
}

func (p *WasmPlugin) InvokeManifestTool(ctx context.Context, handler string, option plugin.InvokePluginToolHandlerOption) plugin.InvokePluginToolHandlerResult {
	raw, err := p.callGuest(ctx, "onInvokePluginTool", map[string]any{
		"Handler":   handler,
		"Arguments": option.Arguments,
	})
	if err != nil {
		return plugin.InvokePluginToolHandlerResult{
			Error: &plugin.PluginToolError{
				Code:    plugin.PluginToolErrorExecutionFailed,
				Message: err.Error(),
			},
		}
	}
	var out plugin.InvokePluginToolHandlerResult
	if len(raw) > 0 && string(raw) != "null" {
		if jsonErr := json.Unmarshal(raw, &out); jsonErr != nil {
			return plugin.InvokePluginToolHandlerResult{
				Error: &plugin.PluginToolError{
					Code:    plugin.PluginToolErrorInvalidOutput,
					Message: jsonErr.Error(),
				},
			}
		}
	}
	return out
}

func (p *WasmPlugin) InvokeManifestAction(ctx context.Context, handler string, subject any) error {
	method := "onExecuteResultAction"
	if _, form := subject.(plugin.ResultFormActionContext); form {
		method = "onSubmitResultActionForm"
	}
	_, err := p.callGuest(ctx, method, map[string]any{
		"Handler":       handler,
		"ActionContext": subject,
	})
	return err
}

// RestoreQueryResult invokes the plugin's optional restoreQueryResult method inside the WASM guest.
func (p *WasmPlugin) RestoreQueryResult(ctx context.Context, req plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	sessionID := util.GetContextSessionId(ctx)
	queryID := util.GetContextQueryId(ctx)
	var previewHost *wasmPreviewHost
	raw, err := p.withCallGate(ctx, func(runCtx context.Context) (json.RawMessage, error) {
		if err := p.ensureLiveModule(runCtx, "restoreQueryResult", nil); err != nil {
			return nil, err
		}
		previewHost = &wasmPreviewHost{plugin: p, generation: p.moduleGeneration.Load(), sessionID: sessionID, queryID: queryID}
		if register, managed := plugin.QueryResultLifetime(ctx); managed {
			release := previewHost.releaseQuery
			defer register(p.host, func() {
				util.Go(util.NewTraceContext(), "release wasm restored result callbacks", func() {
					_ = release(context.Background())
				})
			})
		}
		return p.invokeGuestLocked(runCtx, runCtx, "restoreQueryResult", map[string]any{
			"Request":  req,
			"ResultId": req.RestoredResultID,
		})
	})
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return nil, err
	}
	var qr plugin.QueryResult
	if jsonErr := json.Unmarshal(raw, &qr); jsonErr != nil {
		return nil, jsonErr
	}
	previewHost.bindRow(&qr.Preview)
	return &qr, nil
}

func (p *WasmPlugin) RunScheduled(ctx context.Context, handler string) error {
	_, err := p.callGuest(ctx, "scheduled", map[string]any{"Handler": handler})
	return err
}

func (p *WasmPlugin) RunAlarm(ctx context.Context, alarm plugin.PluginAlarm) error {
	_, err := p.callGuest(ctx, "alarm", map[string]any{"Alarm": alarm})
	return err
}

func (p *WasmPlugin) peakMemoryBytes() uint64 {
	return p.peakMemBytes.Load()
}

func (p *WasmPlugin) recordPeakMemory() uint64 {
	mem := p.memoryBytes()
	if mem == 0 {
		return 0
	}
	for {
		cur := p.peakMemBytes.Load()
		if mem <= cur || p.peakMemBytes.CompareAndSwap(cur, mem) {
			break
		}
	}
	if inst := plugin.GetPluginManager().GetPluginInstanceById(p.metadata.Id); inst != nil {
		inst.RecordPeakMemory(mem)
	}
	return mem
}

// Refresh sends scheduled work and both widget surfaces in one call.
func (p *WasmPlugin) Refresh(ctx context.Context, option plugin.RefreshOption) (result plugin.RefreshResult, err error) {
	raw, err := p.callGuest(ctx, "unifiedRefresh", map[string]any{"Option": option})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}

// GetWidgetSnapshots forwards the instance-scoped request to the plugin.
func (p *WasmPlugin) GetWidgetSnapshots(ctx context.Context, option widget.GetWidgetSnapshotsOption) (result widget.GetWidgetSnapshotsResult, err error) {
	raw, err := p.callGuest(ctx, "getWidgetSnapshots", map[string]any{"Option": option})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}

// RunWidgetAction forwards the instance-scoped request to the plugin.
func (p *WasmPlugin) RunWidgetAction(ctx context.Context, option widget.RunWidgetActionOption) (result widget.RunWidgetActionResult, err error) {
	raw, err := p.callGuest(ctx, "runWidgetAction", map[string]any{"Option": option})
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	return result, err
}

// Glance lets Core pull the selected items and route clicks by their stable action IDs.
func (p *WasmPlugin) Glance(ctx context.Context, request plugin.GlanceRequest) plugin.GlanceResponse {
	raw, err := p.callGuest(ctx, "glance", request)
	var response plugin.GlanceResponse
	if err == nil {
		err = json.Unmarshal(raw, &response)
	}
	if err != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("wasm glance failed for %s: %v", p.metadata.Id, err))
		return plugin.GlanceResponse{}
	}
	for _, item := range response.Items {
		if item.Action != nil {
			item.Action.Action = func(ctx context.Context, action plugin.GlanceActionContext) {
				if _, err := p.callGuest(ctx, "glanceAction", action); err != nil {
					util.GetLogger().Error(ctx, fmt.Sprintf("wasm glance action failed for %s: %v", p.metadata.Id, err))
				}
			}
		}
	}
	return response
}
