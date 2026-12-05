package wasm

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wox/plugin"
	"wox/util"
	"wox/util/selection"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// WasmPlugin adapts a single wazero module instance to Wox's Plugin and host proxy interfaces.
type WasmPlugin struct {
	metadata        plugin.Metadata
	pluginDirectory string
	host            *WasmHost
	hostCtx         context.Context
	runtime         wazero.Runtime
	compiled        wazero.CompiledModule
	stderr          *stderrRing

	apiMu          sync.RWMutex
	api            plugin.API
	lastInitParams atomic.Value // *plugin.InitParams

	callGate   chan struct{}
	activeCall atomic.Pointer[activeGuestCall]
	// Guest callback IDs can be reused by the next module. Core may bind result actions outside callGate.
	moduleGeneration atomic.Uint64

	modMu    sync.RWMutex
	mod      api.Module
	fnAlloc  api.Function
	fnFree   api.Function
	fnHandle api.Function

	closed        atomic.Bool
	tainted       atomic.Bool
	wasmCPUNanos  atomic.Int64
	peakMemBytes  atomic.Uint64
	loggedPeakMem atomic.Uint64

	toastCallbacks *util.HashMap[string, func(context.Context, string)]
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

	_, err := p.callGuest(ctx, "init", map[string]any{
		"PluginDirectory":   initParams.PluginDirectory,
		"BackgroundAllowed": initParams.BackgroundAllowed,
		"Platform":          util.GetCurrentPlatform(),
	})
	return err
}

// invokeInitLocked runs init directly on a freshly recovered module while callGate is held.
func (p *WasmPlugin) invokeInitLocked(ctx context.Context, initParams plugin.InitParams) error {
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	stopWatch := context.AfterFunc(p.hostCtx, cancelRun)
	defer stopWatch()

	env := guestEnvelope{
		Method: "init",
		Params: map[string]any{
			"PluginDirectory":   initParams.PluginDirectory,
			"BackgroundAllowed": initParams.BackgroundAllowed,
			"Platform":          util.GetCurrentPlatform(),
		},
	}
	reqBytes, err := json.Marshal(env)
	if err != nil {
		return err
	}
	reqPtr, err := p.guestAlloc(runCtx, uint32(len(reqBytes)))
	if err != nil {
		return err
	}
	if !p.mod.Memory().Write(reqPtr, reqBytes) {
		p.guestFree(runCtx, reqPtr, uint32(len(reqBytes)))
		return fmt.Errorf("failed to write init request")
	}

	callState := &activeGuestCall{ctx: plugin.GuestCallbackContext(runCtx, false), api: p.resolveAPI(), enterWasm: time.Now()}
	p.activeCall.Store(callState)
	res, err := p.fnHandle.Call(runCtx, uint64(reqPtr), uint64(len(reqBytes)))
	p.activeCall.Store(nil)
	if !callState.inHostCall && !callState.enterWasm.IsZero() {
		p.wasmCPUNanos.Add(time.Since(callState.enterWasm).Nanoseconds())
	}
	p.guestFree(runCtx, reqPtr, uint32(len(reqBytes)))
	if err != nil {
		return err
	}
	if len(res) != 1 {
		return fmt.Errorf("unexpected init return count: %d", len(res))
	}
	resPtr, resLen := unpackPtrLen(res[0])
	defer p.guestFree(runCtx, resPtr, resLen)
	if resLen == 0 {
		return nil
	}
	resBytes, ok := p.mod.Memory().Read(resPtr, resLen)
	if !ok {
		return fmt.Errorf("failed to read init response")
	}
	var resp guestResponseEnvelope
	if err := json.Unmarshal(resBytes, &resp); err != nil {
		return err
	}
	if resp.Error != "" {
		return fmt.Errorf("%s", resp.Error)
	}
	return nil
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
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, query.SessionId), query.Id)
	if query.Type == plugin.QueryTypeSelection {
		var paths []string
		if len(query.Selection.FilePaths) > 0 {
			paths = append(paths, query.Selection.FilePaths...)
		} else if query.Selection.Type == selection.SelectionTypeText {
			candidate := strings.TrimSpace(query.Selection.Text)
			if filepath.IsAbs(candidate) {
				paths = append(paths, candidate)
			}
		}
		if len(paths) > 0 {
			if p.selectionPaths != nil {
				p.selectionPaths.Store(p.selectionKey(query.SessionId, query.Id), paths)
			}
			ctx = plugin.WithTransientReadPaths(ctx, paths)
		}
	}
	if register, managed := plugin.QueryResultLifetime(ctx); managed {
		sessionID, queryID := query.SessionId, query.Id
		defer register(p.host, func() {
			util.Go(util.NewTraceContext(), "release wasm query callbacks", func() {
				if p.closed.Load() {
					return
				}
				_ = p.ReleaseQueryResults(context.Background(), sessionID, queryID)
			})
		})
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

	raw, err := p.callGuest(ctx, "query", payload)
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
	}
	return response, nil
}

func (p *WasmPlugin) CreateActionProxy(actionId string) func(context.Context, plugin.ActionContext) {
	call := p.bindSubscription()
	return func(ctx context.Context, actionContext plugin.ActionContext) {
		ctx = p.attachQuerySelectionPaths(ctx)
		_, err := call(ctx, "action", map[string]any{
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

func (p *WasmPlugin) RetireToolbarSnapshot(ctx context.Context, snapshotId string) {
	_, _ = p.callGuest(ctx, "retireToolbarSnapshot", map[string]any{"HostSnapshotId": snapshotId})
}

func (p *WasmPlugin) DispatchWoxViewPreviewEvent(ctx context.Context, resultID, documentID string, event plugin.WoxViewPreviewEvent) error {
	_, err := p.callGuest(ctx, "woxviewPreviewEvent", map[string]any{
		"ResultId":   resultID,
		"DocumentID": documentID,
		"Event":      event,
	})
	return err
}

func (p *WasmPlugin) ReleasePluginPreview(ctx context.Context, resultID, documentID string) error {
	_, err := p.callGuest(ctx, "releasePluginPreview", map[string]any{
		"ResultId":   resultID,
		"DocumentID": documentID,
	})
	return err
}

func (p *WasmPlugin) ReleaseQueryResults(ctx context.Context, sessionId, queryId string) error {
	if p.selectionPaths != nil {
		p.selectionPaths.Delete(p.selectionKey(sessionId, queryId))
	}
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, sessionId), queryId)
	_, err := p.callGuest(ctx, "releaseQueryResults", map[string]any{
		"SessionId": sessionId,
		"QueryId":   queryId,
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
