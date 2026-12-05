package host

import (
	"context"
	"encoding/json"
	"fmt"
	"wox/network"
	"wox/plugin"
	"wox/util"
	"wox/util/diagnostic"
)

// handleRequestFromPlugin resolves the caller before entering the shared response boundary.
func (w *WebsocketHost) handleRequestFromPlugin(ctx context.Context, request JsonRpcRequest) {
	var caller *plugin.Instance
	if !network.IsOffline() {
		if i := w.owner.Load(); i != nil && i.Metadata.Id == request.PluginId && i.OwnsProcess(w.host) {
			caller = i
		}
	}
	w.respondToPluginRequest(ctx, request, caller)
}

// respondToPluginRequest owns context propagation and exactly one response attempt per call.
func (w *WebsocketHost) respondToPluginRequest(ctx context.Context, request JsonRpcRequest, caller *plugin.Instance) {
	if request.SessionId != "" {
		ctx = util.WithSessionContext(ctx, request.SessionId)
	}
	if request.QueryId != "" {
		ctx = util.WithQueryIdContext(ctx, request.QueryId)
	}
	if request.Method != "Log" {
		util.GetLogger().Info(ctx, fmt.Sprintf("got request from plugin, method: %s", request.Method))
	}
	result, err := w.dispatchPluginRequest(ctx, request, caller)
	w.sendPluginResponse(ctx, request, result, err)
}

// dispatchPluginRequest keeps failures inside the RPC boundary so a recovered API panic cannot strand a host waiter.
func (w *WebsocketHost) dispatchPluginRequest(ctx context.Context, request JsonRpcRequest, caller *plugin.Instance) (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result, err = nil, fmt.Errorf("plugin API panic: %v", recovered)
		}
	}()
	if network.IsOffline() {
		return nil, network.ErrOffline
	}
	if caller == nil {
		return nil, fmt.Errorf("plugin instance %q not found", request.PluginId)
	}
	handler, ok := pluginRequestHandlers[request.Method]
	if !ok {
		return nil, fmt.Errorf("unknown plugin method %q", request.Method)
	}
	return handler(w, ctx, caller, request)
}

// requirePluginParam checks presence rather than emptiness to preserve existing SDK string semantics.
func requirePluginParam(params map[string]string, key string) (string, error) {
	value, ok := params[key]
	if !ok {
		return "", fmt.Errorf("missing required parameter %q", key)
	}
	return value, nil
}

// sendPluginResponse preserves the published envelope, including null error results and empty-string acknowledgements.
func (w *WebsocketHost) sendPluginResponse(ctx context.Context, request JsonRpcRequest, result any, responseErr error) {
	// A call may finish while offline shutdown is beginning. Still settle the local host waiter.
	if responseErr == nil && network.IsOffline() {
		responseErr = network.ErrOffline
	}
	response := JsonRpcResponse{Id: request.Id, Method: request.Method, Type: JsonRpcTypeResponse, Result: result}
	if responseErr != nil {
		response.Result, response.Error = nil, responseErr.Error()
	}
	data, err := json.Marshal(response)
	if err != nil {
		response.Result, response.Error = nil, "failed to marshal response: "+err.Error()
		// With Result removed, the envelope contains only strings and cannot fail to marshal.
		data, _ = json.Marshal(response)
	}
	if response.Error != "" {
		util.GetLogger().Error(ctx, fmt.Sprintf("plugin RPC failed: method=%s", request.Method))
	}
	client := w.websocketClient()
	if client == nil {
		return
	}
	if err := client.Send(ctx, data); err != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("failed to send %s response: %s", request.Method, diagnostic.ErrorKind(err)))
	}
}

// pluginRequestHandler returns the wire result or a transport error; handlers never send replies.
type pluginRequestHandler func(*WebsocketHost, context.Context, *plugin.Instance, JsonRpcRequest) (any, error)

var pluginRequestHandlers = map[string]pluginRequestHandler{
	"AcquireKeepAlive":     (*WebsocketHost).handleAcquireKeepAlive,
	"ReleaseKeepAlive":     (*WebsocketHost).handleReleaseKeepAlive,
	"CreateWindow":         (*WebsocketHost).handleCreateWindow,
	"WindowShow":           (*WebsocketHost).handleWindowOperation,
	"WindowHide":           (*WebsocketHost).handleWindowOperation,
	"WindowClose":          (*WebsocketHost).handleWindowOperation,
	"WindowGetBounds":      (*WebsocketHost).handleWindowOperation,
	"WindowSaveFile":       (*WebsocketHost).handleWindowOperation,
	"WindowSetOptions":     (*WebsocketHost).handleWindowOperation,
	"WindowContentSet":     (*WebsocketHost).handleWindowOperation,
	"WindowContentUpdate":  (*WebsocketHost).handleWindowOperation,
	"WindowContentCommand": (*WebsocketHost).handleWindowOperation,

	"HideApp":                     (*WebsocketHost).handleHideApp,
	"ShowApp":                     (*WebsocketHost).handleShowApp,
	"IsVisible":                   (*WebsocketHost).handleIsVisible,
	"ChangeQuery":                 (*WebsocketHost).handleChangeQuery,
	"RefreshQuery":                (*WebsocketHost).handleRefreshQuery,
	"Copy":                        (*WebsocketHost).handleCopy,
	"Paste":                       (*WebsocketHost).handlePaste,
	"Screenshot":                  (*WebsocketHost).handleScreenshot,
	"GetCacheFolder":              (*WebsocketHost).handleGetCacheFolder,
	"GetThemeColors":              (*WebsocketHost).handleGetThemeColors,
	"GetOSPermissionStatus":       (*WebsocketHost).handleGetOSPermissionStatus,
	"RequestOSPermission":         (*WebsocketHost).handleRequestOSPermission,
	"Notify":                      (*WebsocketHost).handleNotify,
	"ShowToastMsg":                (*WebsocketHost).handleShowToastMsg,
	"PushAttention":               (*WebsocketHost).handlePushAttention,
	"ShowToolbarMsg":              (*WebsocketHost).handleShowToolbarMsg,
	"ClearToolbarMsg":             (*WebsocketHost).handleClearToolbarMsg,
	"Log":                         (*WebsocketHost).handleLog,
	"GetTranslation":              (*WebsocketHost).handleGetTranslation,
	"GetSetting":                  (*WebsocketHost).handleGetSetting,
	"SaveSetting":                 (*WebsocketHost).handleSaveSetting,
	"ListSettings":                (*WebsocketHost).handleListSettings,
	"SetSettings":                 (*WebsocketHost).handleSetSettings,
	"MatchStrings":                (*WebsocketHost).handleMatchStrings,
	"GetDataFolder":               (*WebsocketHost).handleGetDataFolder,
	"ReadDataFile":                (*WebsocketHost).handleReadDataFile,
	"WriteDataFile":               (*WebsocketHost).handleWriteDataFile,
	"DeleteDataFile":              (*WebsocketHost).handleDeleteDataFile,
	"ListDataFiles":               (*WebsocketHost).handleListDataFiles,
	"CopyFileToData":              (*WebsocketHost).handleCopyFileToData,
	"SetSetting":                  (*WebsocketHost).handleSetSetting,
	"OnHotkey":                    (*WebsocketHost).handleOnHotkey,
	"OnPluginSettingChanged":      (*WebsocketHost).handleOnPluginSettingChanged,
	"OnGetDynamicSetting":         (*WebsocketHost).handleOnGetDynamicSetting,
	"OnDeepLink":                  (*WebsocketHost).handleOnDeepLink,
	"OnUnload":                    (*WebsocketHost).handleOnUnload,
	"OnEnterPluginQuery":          (*WebsocketHost).handleOnEnterPluginQuery,
	"OnLeavePluginQuery":          (*WebsocketHost).handleOnLeavePluginQuery,
	"OnDragOut":                   (*WebsocketHost).handleOnDragOut,
	"OnMRURestore":                (*WebsocketHost).handleOnMRURestore,
	"RegisterQueryCommands":       (*WebsocketHost).handleRegisterQueryCommands,
	"RegisterTriggerKeyword":      (*WebsocketHost).handleRegisterTriggerKeyword,
	"GetTriggerKeywords":          (*WebsocketHost).handleGetTriggerKeywords,
	"GetPluginInfo":               (*WebsocketHost).handleGetPluginInfo,
	"UnregisterTriggerKeyword":    (*WebsocketHost).handleUnregisterTriggerKeyword,
	"RegisterResultAction":        (*WebsocketHost).handleRegisterResultAction,
	"UnregisterResultAction":      (*WebsocketHost).handleUnregisterResultAction,
	"RegisterPluginTool":          (*WebsocketHost).handleRegisterPluginTool,
	"UnregisterPluginTool":        (*WebsocketHost).handleUnregisterPluginTool,
	"ListPluginTools":             (*WebsocketHost).handleListPluginTools,
	"InvokePluginTool":            (*WebsocketHost).handleInvokePluginTool,
	"GetUpdatableResult":          (*WebsocketHost).handleGetUpdatableResult,
	"UpdateResult":                (*WebsocketHost).handleUpdateResult,
	"UpdatePluginPreview":         (*WebsocketHost).handleUpdatePluginPreview,
	"UpdatePluginPreviewData":     (*WebsocketHost).handleUpdatePluginPreviewData,
	"RemoveResult":                (*WebsocketHost).handleRemoveResult,
	"PushResults":                 (*WebsocketHost).handlePushResults,
	"ExecuteToolbarMsgAction":     (*WebsocketHost).handleExecuteToolbarMsgAction,
	"AIChatStream":                (*WebsocketHost).handleAIChatStream,
	"HttpFetch":                   (*WebsocketHost).handleHttpFetch,
	"HttpFetchBatch":              (*WebsocketHost).handleHttpFetchBatch,
	"RequestNetworkPermission":    (*WebsocketHost).handleRequestNetworkPermission,
	"ListNetworkPermissions":      (*WebsocketHost).handleListNetworkPermissions,
	"RevokeNetworkPermission":     (*WebsocketHost).handleRevokeNetworkPermission,
	"RequestFilesystemPermission": (*WebsocketHost).handleRequestFilesystemPermission,
	"ListFilesystemPermissions":   (*WebsocketHost).handleListFilesystemPermissions,
	"RevokeFilesystemPermission":  (*WebsocketHost).handleRevokeFilesystemPermission,
	"OpenURL":                     (*WebsocketHost).handleOpenURL,
	"CreateAlarm":                 (*WebsocketHost).handleCreateAlarm,
	"ClearAlarm":                  (*WebsocketHost).handleClearAlarm,
	"ClearAllAlarms":              (*WebsocketHost).handleClearAllAlarms,
	"GetAlarm":                    (*WebsocketHost).handleGetAlarm,
	"ListAlarms":                  (*WebsocketHost).handleListAlarms,
	"PlayAudio":                   (*WebsocketHost).handlePlayAudio,
	"ControlAudio":                (*WebsocketHost).handleControlAudio,
	"GetAudioState":               (*WebsocketHost).handleGetAudioState,
}

func (w *WebsocketHost) handleMatchStrings(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.MatchStringsOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, err
	}
	return instance.API.MatchStrings(ctx, option), nil
}

// handleHttpFetch adapts the HttpFetch wire call to the plugin API.
func (w *WebsocketHost) handleHttpFetch(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.HttpFetchOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal HttpFetch option: %w", err)
	}
	return instance.API.HttpFetch(ctx, option), nil
}

// handleHttpFetchBatch adapts the HttpFetchBatch wire call to the plugin API.
func (w *WebsocketHost) handleHttpFetchBatch(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.HttpFetchBatchOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal HttpFetchBatch option: %w", err)
	}
	return instance.API.HttpFetchBatch(ctx, option), nil
}

func (w *WebsocketHost) handleRequestNetworkPermission(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.NetworkPermissionRequestOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal RequestNetworkPermission option: %w", err)
	}
	return instance.API.RequestNetworkPermission(ctx, option), nil
}

func (w *WebsocketHost) handleListNetworkPermissions(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListNetworkPermissionsOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ListNetworkPermissions option: %w", err)
		}
	}
	return instance.API.ListNetworkPermissions(ctx, option), nil
}

func (w *WebsocketHost) handleRevokeNetworkPermission(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.RevokeNetworkPermissionOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal RevokeNetworkPermission option: %w", err)
	}
	return instance.API.RevokeNetworkPermission(ctx, option), nil
}

func (w *WebsocketHost) handleRequestFilesystemPermission(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.FilesystemPermissionRequestOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal RequestFilesystemPermission option: %w", err)
	}
	return instance.API.RequestFilesystemPermission(ctx, option), nil
}

func (w *WebsocketHost) handleListFilesystemPermissions(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListFilesystemPermissionsOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ListFilesystemPermissions option: %w", err)
		}
	}
	return instance.API.ListFilesystemPermissions(ctx, option), nil
}

func (w *WebsocketHost) handleRevokeFilesystemPermission(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.RevokeFilesystemPermissionOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal RevokeFilesystemPermission option: %w", err)
	}
	return instance.API.RevokeFilesystemPermission(ctx, option), nil
}

// handleOpenURL adapts the OpenURL wire call to the plugin API.
func (w *WebsocketHost) handleOpenURL(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.OpenURLOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal OpenURL option: %w", err)
	}
	return instance.API.OpenURL(ctx, option), nil
}

func (w *WebsocketHost) handleCreateAlarm(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.CreateAlarmOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal CreateAlarm option: %w", err)
	}
	return instance.API.CreateAlarm(ctx, option), nil
}

func (w *WebsocketHost) handleClearAlarm(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ClearAlarmOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ClearAlarm option: %w", err)
	}
	return instance.API.ClearAlarm(ctx, option), nil
}

func (w *WebsocketHost) handleClearAllAlarms(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ClearAllAlarmsOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ClearAllAlarms option: %w", err)
		}
	}
	return instance.API.ClearAllAlarms(ctx, option), nil
}

func (w *WebsocketHost) handleGetAlarm(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.GetAlarmOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal GetAlarm option: %w", err)
	}
	return instance.API.GetAlarm(ctx, option), nil
}

func (w *WebsocketHost) handleListAlarms(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListAlarmsOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ListAlarms option: %w", err)
		}
	}
	return instance.API.ListAlarms(ctx, option), nil
}

func (w *WebsocketHost) handlePlayAudio(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.PlayAudioOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal PlayAudio option: %w", err)
	}
	callbackID := request.Params["callbackId"]
	if callbackID != "" {
		metadata := instance.Metadata
		option.OnEvent = func(cbCtx context.Context, ev plugin.AudioEvent) {
			evJSON, _ := json.Marshal(ev)
			_, _ = w.invokeMethod(cbCtx, metadata, "onAudioEvent", map[string]string{
				"callbackId": callbackID,
				"event":      string(evJSON),
			})
		}
	}
	return instance.API.PlayAudio(ctx, option), nil
}

func (w *WebsocketHost) handleControlAudio(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ControlAudioOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ControlAudio option: %w", err)
	}
	return instance.API.ControlAudio(ctx, option), nil
}

func (w *WebsocketHost) handleGetAudioState(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.GetAudioStateOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal GetAudioState option: %w", err)
	}
	return instance.API.GetAudioState(ctx, option), nil
}

func (w *WebsocketHost) handleReadDataFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ReadDataFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ReadDataFile option: %w", err)
	}
	return instance.API.ReadDataFile(ctx, option), nil
}

func (w *WebsocketHost) handleWriteDataFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.WriteDataFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal WriteDataFile option: %w", err)
	}
	return instance.API.WriteDataFile(ctx, option), nil
}

func (w *WebsocketHost) handleDeleteDataFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.DeleteDataFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal DeleteDataFile option: %w", err)
	}
	return instance.API.DeleteDataFile(ctx, option), nil
}

func (w *WebsocketHost) handleListDataFiles(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListDataFilesOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ListDataFiles option: %w", err)
		}
	}
	return instance.API.ListDataFiles(ctx, option), nil
}

func (w *WebsocketHost) handleCopyFileToData(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.CopyFileToDataOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal CopyFileToData option: %w", err)
	}
	return instance.API.CopyFileToData(ctx, option), nil
}
