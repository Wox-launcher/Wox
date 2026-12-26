package host

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
	"wox/common"
	"wox/common/widget"
	"wox/plugin"
	"wox/util"
)

type IPCPlugin struct {
	metadata plugin.Metadata
	ipcHost  *IPCHost
}

// DispatchWoxViewPreviewEvent sends a result-scoped event to its owning host.
func (w *IPCPlugin) DispatchWoxViewPreviewEvent(ctx context.Context, resultID, documentID string, event plugin.WoxViewPreviewEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	params := map[string]string{"ResultId": resultID, "DocumentID": documentID, "Event": string(data)}
	if event.Type == plugin.WoxViewPreviewEventShow || event.Type == plugin.WoxViewPreviewEventHide {
		params["Lifecycle"] = "true"
	}
	_, err = w.ipcHost.invokeMethod(ctx, w.metadata, "woxviewPreviewEvent", params)
	return err
}

// ReleasePluginPreview releases the host-side callback after the UI unmounts it.
func (w *IPCPlugin) ReleasePluginPreview(ctx context.Context, resultID, documentID string) error {
	_, err := w.ipcHost.invokeMethod(ctx, w.metadata, "releasePluginPreview", map[string]string{"ResultId": resultID, "DocumentID": documentID})
	return err
}

func NewIPCPlugin(metadata plugin.Metadata, ipcHost *IPCHost) *IPCPlugin {
	return &IPCPlugin{
		metadata: metadata,
		ipcHost:  ipcHost,
	}
}

func (w *IPCPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	if err := w.InitWithError(ctx, initParams); err != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("third-party plugin init failed: %T", err))
	}
}

// InitWithError runs the host init RPC and returns the transport or plugin error.
func (w *IPCPlugin) InitWithError(ctx context.Context, initParams plugin.InitParams) error {
	_, err := w.ipcHost.invokeMethod(ctx, w.metadata, "init", map[string]string{
		"PluginDirectory":   initParams.PluginDirectory,
		"BackgroundAllowed": strconv.FormatBool(initParams.BackgroundAllowed),
	})
	return err
}

// CreateActionProxy creates a proxy callback for an action that will invoke the host's action method
func (w *IPCPlugin) CreateActionProxy(actionId string) func(context.Context, plugin.ActionContext) {
	return func(ctx context.Context, actionContext plugin.ActionContext) {
		_, actionErr := w.ipcHost.invokeMethod(ctx, w.metadata, "action", common.ContextData{
			"ResultId":       actionContext.ResultId,
			"ActionId":       actionId,
			"ResultActionId": actionContext.ResultActionId,
			"ContextData":    actionContext.ContextData.Marshal(),
		})
		if actionErr != nil {
			actionContext.ReportDispatchError(actionErr)
			util.GetLogger().Error(ctx, fmt.Sprintf("third-party plugin action failed: %T", actionErr))
		}
	}
}

// CreateFormActionProxy creates a proxy callback for a form action that will invoke the host's formAction method
func (w *IPCPlugin) CreateFormActionProxy(actionId string) func(context.Context, plugin.FormActionContext) {
	return func(ctx context.Context, actionContext plugin.FormActionContext) {
		valuesJson, _ := json.Marshal(actionContext.Values)
		_, actionErr := w.ipcHost.invokeMethod(ctx, w.metadata, "formAction", common.ContextData{
			"ResultId":       actionContext.ResultId,
			"ActionId":       actionId,
			"ResultActionId": actionContext.ResultActionId,
			"ContextData":    actionContext.ContextData.Marshal(),
			"Values":         string(valuesJson),
		})
		if actionErr != nil {
			actionContext.ReportDispatchError(actionErr)
			util.GetLogger().Error(ctx, fmt.Sprintf("third-party plugin form action failed: %T", actionErr))
		}
	}
}

func (w *IPCPlugin) CreateToolbarMsgActionProxy(actionId string) func(context.Context, plugin.ToolbarMsgActionContext) {
	return w.CreateManagedToolbarMsgActionProxy(actionId, "")
}

// CreateManagedToolbarMsgActionProxy routes an action to its host-owned message snapshot.
func (w *IPCPlugin) CreateManagedToolbarMsgActionProxy(actionId, snapshotId string) func(context.Context, plugin.ToolbarMsgActionContext) {
	return func(ctx context.Context, actionContext plugin.ToolbarMsgActionContext) {
		_, actionErr := w.ipcHost.invokeMethod(ctx, w.metadata, "toolbarMsgAction", common.ContextData{
			"ToolbarMsgId":       actionContext.ToolbarMsgId,
			"ActionId":           actionId,
			"ToolbarMsgActionId": actionContext.ToolbarMsgActionId,
			"HostSnapshotId":     snapshotId,
			"ContextData":        actionContext.ContextData.Marshal(),
		})
		if actionErr != nil {
			util.GetLogger().Error(ctx, fmt.Sprintf("third-party plugin toolbar msg action failed: %T", actionErr))
		}
	}
}

// RetireToolbarSnapshot removes one retired message and all its host callbacks.
func (w *IPCPlugin) RetireToolbarSnapshot(ctx context.Context, snapshotId string) {
	client := w.ipcHost.hostClient()
	logged := false
	for client != nil && w.ipcHost.hostClient() == client {
		if _, err := w.ipcHost.invokeMethod(ctx, w.metadata, "retireToolbarSnapshot", common.ContextData{"HostSnapshotId": snapshotId}); err == nil {
			return
		} else if !logged {
			util.GetLogger().Debug(ctx, fmt.Sprintf("third-party plugin retrying toolbar callback cleanup: %s", err))
			logged = true
		}
		// The same host can reconnect; a replacement host owns a fresh callback store.
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (w *IPCPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	response, queryErr := w.QueryWithError(ctx, query)
	if ctx.Err() != nil {
		return plugin.QueryResponse{}
	}
	if queryErr != nil {
		return plugin.QueryResponse{
			QueryFailed: true,
			Results:     []plugin.QueryResult{plugin.GetPluginManager().GetResultForFailedQuery(ctx, w.metadata, query, queryErr)},
		}
	}
	return response
}

// QueryWithError runs the host query RPC and returns the transport or decode error.
func (w *IPCPlugin) QueryWithError(ctx context.Context, query plugin.Query) (plugin.QueryResponse, error) {
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, query.SessionId), query.Id)
	selectionJson, marshalErr := json.Marshal(query.Selection)
	if marshalErr != nil {
		return plugin.QueryResponse{}, fmt.Errorf("failed to marshal plugin query selection: %w", marshalErr)
	}

	envJson, marshalEnvErr := json.Marshal(query.Env)
	if marshalEnvErr != nil {
		return plugin.QueryResponse{}, fmt.Errorf("failed to marshal plugin query env: %w", marshalEnvErr)
	}

	queryRefinements := query.Refinements
	if queryRefinements == nil {
		// External hosts normalize legacy query returns into QueryResponse, so
		// they also expect selected refinements to arrive as an object.
		queryRefinements = map[string]string{}
	}
	refinementsJson, marshalRefinementsErr := json.Marshal(queryRefinements)
	if marshalRefinementsErr != nil {
		return plugin.QueryResponse{}, fmt.Errorf("failed to marshal plugin query refinements: %w", marshalRefinementsErr)
	}
	queryContextData := query.ContextData
	if queryContextData == nil {
		queryContextData = common.ContextData{}
	}
	contextDataJson, marshalContextDataErr := json.Marshal(queryContextData)
	if marshalContextDataErr != nil {
		return plugin.QueryResponse{}, fmt.Errorf("failed to marshal plugin query context data: %w", marshalContextDataErr)
	}

	structureJSON, err := json.Marshal(query.QueryHint)
	if err != nil {
		return plugin.QueryResponse{}, err
	}
	// Send both Id and QueryId while hosts move to QueryResponse. Older host
	// code looked for QueryId, while the Go model field is Id.
	// QueryScope stays core-internal and is not forwarded to external plugin hosts.
	rawResults, queryErr := w.ipcHost.invokeMethod(ctx, w.metadata, "query", map[string]string{
		"Id":             query.Id,
		"QueryId":        query.Id,
		"SessionId":      query.SessionId,
		"Type":           query.Type,
		"RawQuery":       query.RawQuery,
		"QueryHint":      string(structureJSON),
		"TriggerKeyword": query.TriggerKeyword,
		"Command":        query.Command,
		"Search":         query.Search,
		"Selection":      string(selectionJson),
		"Env":            string(envJson),
		"Refinements":    string(refinementsJson),
		"ContextData":    string(contextDataJson),
	})
	if queryErr != nil {
		if ctx.Err() == nil {
			util.GetLogger().Error(ctx, fmt.Sprintf("third-party plugin query failed: %T", queryErr))
		}
		return plugin.QueryResponse{}, queryErr
	}

	var response struct {
		plugin.QueryResponse
		QuerySkipped bool
	}
	marshalData, marshalErr := json.Marshal(rawResults)
	if marshalErr != nil {
		return plugin.QueryResponse{}, fmt.Errorf("failed to marshal plugin query response: %w", marshalErr)
	}
	// Node.js and Python hosts normalize legacy Result[] returns before they
	// cross back into Go, so core only accepts the QueryResponse object here.
	unmarshalErr := json.Unmarshal(marshalData, &response)
	if unmarshalErr != nil {
		return plugin.QueryResponse{}, fmt.Errorf("failed to unmarshal query response: %w", unmarshalErr)
	}

	response.QueryBackpressured = response.QuerySkipped
	return response.QueryResponse, nil
}

// InvokeManifestTool uses the same opaque parent token as a dynamically registered tool.
func (w *IPCPlugin) InvokeManifestTool(ctx context.Context, handler string, option plugin.InvokePluginToolHandlerOption) plugin.InvokePluginToolHandlerResult {
	return w.ipcHost.invokeTool(ctx, w.metadata, map[string]string{"Handler": handler}, option)
}

func (w *IPCPlugin) InvokeManifestAction(ctx context.Context, handler string, subject any) error {
	data, err := json.Marshal(subject)
	if err != nil {
		return err
	}
	method := "onExecuteResultAction"
	if _, form := subject.(plugin.ResultFormActionContext); form {
		method = "onSubmitResultActionForm"
	}
	_, err = w.ipcHost.invokeMethod(ctx, w.metadata, method, map[string]string{"Handler": handler, "ActionContext": string(data)})
	return err
}

// RestoreQueryResult invokes the plugin's optional restoreQueryResult method over private IPC.
func (w *IPCPlugin) RestoreQueryResult(ctx context.Context, req plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	reqJson, marshalErr := json.Marshal(req)
	if marshalErr != nil {
		return nil, marshalErr
	}
	result, invokeErr := w.ipcHost.invokeMethod(ctx, w.metadata, "restoreQueryResult", map[string]string{
		"Request":  string(reqJson),
		"ResultId": req.RestoredResultID,
	})
	if invokeErr != nil || result == nil {
		return nil, invokeErr
	}
	var queryResult plugin.QueryResult
	if decodeErr := w.ipcHost.decodeHostResult(result, &queryResult); decodeErr != nil {
		return nil, decodeErr
	}
	return &queryResult, nil
}

func (w *IPCPlugin) RunScheduled(ctx context.Context, handler string) error {
	_, err := w.ipcHost.invokeMethod(ctx, w.metadata, "scheduled", map[string]string{"Handler": handler})
	return err
}

func (w *IPCPlugin) RunAlarm(ctx context.Context, alarm plugin.PluginAlarm) error {
	data, err := json.Marshal(alarm)
	if err != nil {
		return err
	}
	_, err = w.ipcHost.invokeMethod(ctx, w.metadata, "alarm", map[string]string{"Alarm": string(data)})
	return err
}

// Refresh sends scheduled work and both widget surfaces in one call.
func (w *IPCPlugin) Refresh(ctx context.Context, option plugin.RefreshOption) (result plugin.RefreshResult, err error) {
	payload, err := json.Marshal(option)
	if err != nil {
		return result, err
	}
	raw, err := w.ipcHost.invokeMethod(ctx, w.metadata, "unifiedRefresh", map[string]string{"Option": string(payload)})
	if err == nil {
		err = w.ipcHost.decodeHostResult(raw, &result)
	}
	return result, err
}

// GetWidgetSnapshots forwards the instance-scoped request to the plugin.
func (w *IPCPlugin) GetWidgetSnapshots(ctx context.Context, option widget.GetWidgetSnapshotsOption) (result widget.GetWidgetSnapshotsResult, err error) {
	payload, err := json.Marshal(option)
	if err != nil {
		return result, err
	}
	raw, err := w.ipcHost.invokeMethod(ctx, w.metadata, "getWidgetSnapshots", map[string]string{"Option": string(payload)})
	if err == nil {
		err = w.ipcHost.decodeHostResult(raw, &result)
	}
	return result, err
}

// RunWidgetAction forwards the instance-scoped request to the plugin.
func (w *IPCPlugin) RunWidgetAction(ctx context.Context, option widget.RunWidgetActionOption) (result widget.RunWidgetActionResult, err error) {
	payload, err := json.Marshal(option)
	if err != nil {
		return result, err
	}
	raw, err := w.ipcHost.invokeMethod(ctx, w.metadata, "runWidgetAction", map[string]string{"Option": string(payload)})
	if err == nil {
		err = w.ipcHost.decodeHostResult(raw, &result)
	}
	return result, err
}
