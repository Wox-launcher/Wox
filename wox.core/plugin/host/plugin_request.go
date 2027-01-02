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
func (w *IPCHost) handleRequestFromPlugin(ctx context.Context, request JsonRpcRequest) {
	var caller *plugin.Instance
	if !network.IsOffline() {
		if i := w.owner.Load(); i != nil && i.Metadata.Id == request.PluginId && i.OwnsProcess(w.host) {
			caller = i
		}
	}
	w.respondToPluginRequest(ctx, request, caller)
}

// respondToPluginRequest owns context propagation and exactly one response attempt per call.
func (w *IPCHost) respondToPluginRequest(ctx context.Context, request JsonRpcRequest, caller *plugin.Instance) {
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
func (w *IPCHost) dispatchPluginRequest(ctx context.Context, request JsonRpcRequest, caller *plugin.Instance) (result any, err error) {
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
func (w *IPCHost) sendPluginResponse(ctx context.Context, request JsonRpcRequest, result any, responseErr error) {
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
	client := w.hostClient()
	if client == nil {
		return
	}
	if err := client.Send(ctx, data); err != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("failed to send %s response: %s", request.Method, diagnostic.ErrorKind(err)))
	}
}

// pluginRequestHandler returns the wire result or a transport error; handlers never send replies.
type pluginRequestHandler func(*IPCHost, context.Context, *plugin.Instance, JsonRpcRequest) (any, error)

var pluginRequestHandlers = map[string]pluginRequestHandler{
	"AcquireKeepAlive":     (*IPCHost).handleAcquireKeepAlive,
	"ReleaseKeepAlive":     (*IPCHost).handleReleaseKeepAlive,
	"CreateWindow":         (*IPCHost).handleCreateWindow,
	"WindowShow":           (*IPCHost).handleWindowOperation,
	"WindowHide":           (*IPCHost).handleWindowOperation,
	"WindowClose":          (*IPCHost).handleWindowOperation,
	"WindowGetBounds":      (*IPCHost).handleWindowOperation,
	"WindowSaveFile":       (*IPCHost).handleWindowOperation,
	"WindowSetOptions":     (*IPCHost).handleWindowOperation,
	"WindowContentSet":     (*IPCHost).handleWindowOperation,
	"WindowContentUpdate":  (*IPCHost).handleWindowOperation,
	"WindowContentCommand": (*IPCHost).handleWindowOperation,

	"HideApp":                     (*IPCHost).handleHideApp,
	"ShowApp":                     (*IPCHost).handleShowApp,
	"IsVisible":                   (*IPCHost).handleIsVisible,
	"ChangeQuery":                 (*IPCHost).handleChangeQuery,
	"RefreshQuery":                (*IPCHost).handleRefreshQuery,
	"Copy":                        (*IPCHost).handleCopy,
	"GetClipboardRevision":        (*IPCHost).handleGetClipboardRevision,
	"CopyIfUnchanged":             (*IPCHost).handleCopyIfUnchanged,
	"Paste":                       (*IPCHost).handlePaste,
	"ListQueryHotkeys":            (*IPCHost).handleListQueryHotkeys,
	"Confirm":                     (*IPCHost).handleConfirm,
	"PromptQueryHotkey":           (*IPCHost).handlePromptQueryHotkey,
	"Screenshot":                  (*IPCHost).handleScreenshot,
	"GetCacheFolder":              (*IPCHost).handleGetCacheFolder,
	"GetThemeColors":              (*IPCHost).handleGetThemeColors,
	"GetOSPermissionStatus":       (*IPCHost).handleGetOSPermissionStatus,
	"RequestOSPermission":         (*IPCHost).handleRequestOSPermission,
	"Notify":                      (*IPCHost).handleNotify,
	"ShowToastMsg":                (*IPCHost).handleShowToastMsg,
	"MarkAttentionRead":           (*IPCHost).handleMarkAttentionRead,
	"PushAttention":               (*IPCHost).handlePushAttention,
	"ShowToolbarMsg":              (*IPCHost).handleShowToolbarMsg,
	"ClearToolbarMsg":             (*IPCHost).handleClearToolbarMsg,
	"Log":                         (*IPCHost).handleLog,
	"GetTranslation":              (*IPCHost).handleGetTranslation,
	"GetSetting":                  (*IPCHost).handleGetSetting,
	"SaveSetting":                 (*IPCHost).handleSaveSetting,
	"ListSettings":                (*IPCHost).handleListSettings,
	"SetSettings":                 (*IPCHost).handleSetSettings,
	"MatchStrings":                (*IPCHost).handleMatchStrings,
	"GetDataFolder":               (*IPCHost).handleGetDataFolder,
	"ReadDataFile":                (*IPCHost).handleReadDataFile,
	"WriteDataFile":               (*IPCHost).handleWriteDataFile,
	"DeleteDataFile":              (*IPCHost).handleDeleteDataFile,
	"ListDataFiles":               (*IPCHost).handleListDataFiles,
	"CopyFileToData":              (*IPCHost).handleCopyFileToData,
	"EnsureDataFile":              (*IPCHost).handleEnsureDataFile,
	"SyncDataFile":                (*IPCHost).handleSyncDataFile,
	"OpenDataFile":                (*IPCHost).handleOpenDataFile,
	"SetSetting":                  (*IPCHost).handleSetSetting,
	"OnHotkey":                    (*IPCHost).handleOnHotkey,
	"OnPluginSettingChanged":      (*IPCHost).handleOnPluginSettingChanged,
	"RegisterSettingPage":         (*IPCHost).handleSettingPage,
	"UnregisterSettingPage":       (*IPCHost).handleSettingPage,
	"UpdateSettingPage":           (*IPCHost).handleSettingPage,
	"OnGetDynamicSetting":         (*IPCHost).handleOnGetDynamicSetting,
	"OnDeepLink":                  (*IPCHost).handleOnDeepLink,
	"OnUnload":                    (*IPCHost).handleOnUnload,
	"OnEnterPluginQuery":          (*IPCHost).handleOnEnterPluginQuery,
	"OnLeavePluginQuery":          (*IPCHost).handleOnLeavePluginQuery,
	"OnDragOut":                   (*IPCHost).handleOnDragOut,
	"OnMRURestore":                (*IPCHost).handleOnMRURestore,
	"RegisterQueryCommands":       (*IPCHost).handleRegisterQueryCommands,
	"RegisterTriggerKeyword":      (*IPCHost).handleRegisterTriggerKeyword,
	"GetTriggerKeywords":          (*IPCHost).handleGetTriggerKeywords,
	"GetPluginInfo":               (*IPCHost).handleGetPluginInfo,
	"UnregisterTriggerKeyword":    (*IPCHost).handleUnregisterTriggerKeyword,
	"RegisterResultAction":        (*IPCHost).handleRegisterResultAction,
	"UnregisterResultAction":      (*IPCHost).handleUnregisterResultAction,
	"RegisterPluginTool":          (*IPCHost).handleRegisterPluginTool,
	"UnregisterPluginTool":        (*IPCHost).handleUnregisterPluginTool,
	"ListPluginTools":             (*IPCHost).handleListPluginTools,
	"InvokePluginTool":            (*IPCHost).handleInvokePluginTool,
	"GetUpdatableResult":          (*IPCHost).handleGetUpdatableResult,
	"UpdateResult":                (*IPCHost).handleUpdateResult,
	"UpdatePluginPreview":         (*IPCHost).handleUpdatePluginPreview,
	"UpdatePluginPreviewData":     (*IPCHost).handleUpdatePluginPreviewData,
	"RemoveResult":                (*IPCHost).handleRemoveResult,
	"PushResults":                 (*IPCHost).handlePushResults,
	"ExecuteToolbarMsgAction":     (*IPCHost).handleExecuteToolbarMsgAction,
	"AIChatStream":                (*IPCHost).handleAIChatStream,
	"HttpFetch":                   (*IPCHost).handleHttpFetch,
	"HttpFetchBatch":              (*IPCHost).handleHttpFetchBatch,
	"StartHttpRequest":            (*IPCHost).handleStartHttpRequest,
	"CancelHttpRequest":           (*IPCHost).handleCancelHttpRequest,
	"GetHttpRequestStatus":        (*IPCHost).handleGetHttpRequestStatus,
	"RequestNetworkPermission":    (*IPCHost).handleRequestNetworkPermission,
	"ListNetworkPermissions":      (*IPCHost).handleListNetworkPermissions,
	"RevokeNetworkPermission":     (*IPCHost).handleRevokeNetworkPermission,
	"RequestFilesystemPermission": (*IPCHost).handleRequestFilesystemPermission,
	"ListFilesystemPermissions":   (*IPCHost).handleListFilesystemPermissions,
	"RevokeFilesystemPermission":  (*IPCHost).handleRevokeFilesystemPermission,
	"WriteFile":                   (*IPCHost).handleWriteFile,
	"ReadFile":                    (*IPCHost).handleReadFile,
	"CreateDir":                   (*IPCHost).handleCreateDir,
	"MovePath":                    (*IPCHost).handleMovePath,
	"DeletePath":                  (*IPCHost).handleDeletePath,
	"OpenURL":                     (*IPCHost).handleOpenURL,
	"CreateAlarm":                 (*IPCHost).handleCreateAlarm,
	"ClearAlarm":                  (*IPCHost).handleClearAlarm,
	"ClearAllAlarms":              (*IPCHost).handleClearAllAlarms,
	"GetAlarm":                    (*IPCHost).handleGetAlarm,
	"ListAlarms":                  (*IPCHost).handleListAlarms,
	"PlayAudio":                   (*IPCHost).handlePlayAudio,
	"ControlAudio":                (*IPCHost).handleControlAudio,
	"GetAudioState":               (*IPCHost).handleGetAudioState,
	"SpeakText":                   (*IPCHost).handleSpeakText,
	"StopSpeech":                  (*IPCHost).handleStopSpeech,
	"ListSpeechVoices":            (*IPCHost).handleListSpeechVoices,
}

func (w *IPCHost) handleMatchStrings(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.MatchStringsOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, err
	}
	return instance.API.MatchStrings(ctx, option), nil
}

// handleHttpFetch adapts the HttpFetch wire call to the plugin API.
func (w *IPCHost) handleHttpFetch(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.HttpFetchOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal HttpFetch option: %w", err)
	}
	return instance.API.HttpFetch(ctx, option), nil
}

// handleHttpFetchBatch adapts the HttpFetchBatch wire call to the plugin API.
func (w *IPCHost) handleHttpFetchBatch(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.HttpFetchBatchOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal HttpFetchBatch option: %w", err)
	}
	return instance.API.HttpFetchBatch(ctx, option), nil
}

func (w *IPCHost) handleStartHttpRequest(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.StartHttpRequestOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal StartHttpRequest option: %w", err)
	}
	callbackID := request.Params["callbackId"]
	if callbackID != "" {
		metadata := instance.Metadata
		option.OnEvent = func(cbCtx context.Context, ev plugin.HttpRequestEvent) bool {
			evJSON, _ := json.Marshal(ev)
			raw, err := w.invokeMethod(cbCtx, metadata, "onHttpRequestEvent", map[string]string{
				"callbackId": callbackID,
				"event":      string(evJSON),
			})
			if err != nil {
				return true
			}
			// Returning false or {"Continue": false} cancels the stream; empty/missing replies continue.
			switch v := raw.(type) {
			case bool:
				return v
			case map[string]any:
				if cont, ok := v["Continue"].(bool); ok {
					return cont
				}
			}
			return true
		}
	}
	return instance.API.StartHttpRequest(ctx, option), nil
}

func (w *IPCHost) handleCancelHttpRequest(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.CancelHttpRequestOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal CancelHttpRequest option: %w", err)
	}
	return instance.API.CancelHttpRequest(ctx, option), nil
}

func (w *IPCHost) handleGetHttpRequestStatus(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.GetHttpRequestStatusOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal GetHttpRequestStatus option: %w", err)
	}
	return instance.API.GetHttpRequestStatus(ctx, option), nil
}

func (w *IPCHost) handleRequestNetworkPermission(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.NetworkPermissionRequestOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal RequestNetworkPermission option: %w", err)
	}
	return instance.API.RequestNetworkPermission(ctx, option), nil
}

func (w *IPCHost) handleListNetworkPermissions(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListNetworkPermissionsOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ListNetworkPermissions option: %w", err)
		}
	}
	return instance.API.ListNetworkPermissions(ctx, option), nil
}

func (w *IPCHost) handleRevokeNetworkPermission(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.RevokeNetworkPermissionOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal RevokeNetworkPermission option: %w", err)
	}
	return instance.API.RevokeNetworkPermission(ctx, option), nil
}

func (w *IPCHost) handleRequestFilesystemPermission(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.FilesystemPermissionRequestOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal RequestFilesystemPermission option: %w", err)
	}
	return instance.API.RequestFilesystemPermission(ctx, option), nil
}

func (w *IPCHost) handleListFilesystemPermissions(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListFilesystemPermissionsOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ListFilesystemPermissions option: %w", err)
		}
	}
	return instance.API.ListFilesystemPermissions(ctx, option), nil
}

func (w *IPCHost) handleRevokeFilesystemPermission(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.RevokeFilesystemPermissionOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal RevokeFilesystemPermission option: %w", err)
	}
	return instance.API.RevokeFilesystemPermission(ctx, option), nil
}

func (w *IPCHost) handleWriteFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.WriteFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal WriteFile option: %w", err)
	}
	return instance.API.WriteFile(ctx, option), nil
}

func (w *IPCHost) handleReadFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ReadFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ReadFile option: %w", err)
	}
	return instance.API.ReadFile(ctx, option), nil
}

func (w *IPCHost) handleCreateDir(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.CreateDirOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal CreateDir option: %w", err)
	}
	return instance.API.CreateDir(ctx, option), nil
}

func (w *IPCHost) handleMovePath(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.MovePathOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal MovePath option: %w", err)
	}
	return instance.API.MovePath(ctx, option), nil
}

func (w *IPCHost) handleDeletePath(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.DeletePathOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal DeletePath option: %w", err)
	}
	return instance.API.DeletePath(ctx, option), nil
}

// handleOpenURL adapts the OpenURL wire call to the plugin API.
func (w *IPCHost) handleOpenURL(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.OpenURLOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal OpenURL option: %w", err)
	}
	return instance.API.OpenURL(ctx, option), nil
}

func (w *IPCHost) handleCreateAlarm(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.CreateAlarmOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal CreateAlarm option: %w", err)
	}
	return instance.API.CreateAlarm(ctx, option), nil
}

func (w *IPCHost) handleClearAlarm(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ClearAlarmOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ClearAlarm option: %w", err)
	}
	return instance.API.ClearAlarm(ctx, option), nil
}

func (w *IPCHost) handleClearAllAlarms(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ClearAllAlarmsOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ClearAllAlarms option: %w", err)
		}
	}
	return instance.API.ClearAllAlarms(ctx, option), nil
}

func (w *IPCHost) handleGetAlarm(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.GetAlarmOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal GetAlarm option: %w", err)
	}
	return instance.API.GetAlarm(ctx, option), nil
}

func (w *IPCHost) handleListAlarms(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListAlarmsOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ListAlarms option: %w", err)
		}
	}
	return instance.API.ListAlarms(ctx, option), nil
}

func (w *IPCHost) handlePlayAudio(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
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

func (w *IPCHost) handleControlAudio(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ControlAudioOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ControlAudio option: %w", err)
	}
	return instance.API.ControlAudio(ctx, option), nil
}

func (w *IPCHost) handleGetAudioState(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.GetAudioStateOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal GetAudioState option: %w", err)
	}
	return instance.API.GetAudioState(ctx, option), nil
}

func (w *IPCHost) handleSpeakText(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.SpeakTextOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal SpeakText option: %w", err)
	}
	callbackID := request.Params["callbackId"]
	if callbackID != "" {
		metadata := instance.Metadata
		option.OnEvent = func(cbCtx context.Context, ev plugin.SpeechEvent) {
			evJSON, _ := json.Marshal(ev)
			_, _ = w.invokeMethod(cbCtx, metadata, "onSpeechEvent", map[string]string{
				"callbackId": callbackID,
				"event":      string(evJSON),
			})
		}
	}
	return instance.API.SpeakText(ctx, option), nil
}

func (w *IPCHost) handleStopSpeech(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.StopSpeechOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal StopSpeech option: %w", err)
		}
	}
	return instance.API.StopSpeech(ctx, option), nil
}

func (w *IPCHost) handleListSpeechVoices(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListSpeechVoicesOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ListSpeechVoices option: %w", err)
		}
	}
	return instance.API.ListSpeechVoices(ctx, option), nil
}

func (w *IPCHost) handleReadDataFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ReadDataFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal ReadDataFile option: %w", err)
	}
	return instance.API.ReadDataFile(ctx, option), nil
}

func (w *IPCHost) handleWriteDataFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.WriteDataFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal WriteDataFile option: %w", err)
	}
	return instance.API.WriteDataFile(ctx, option), nil
}

func (w *IPCHost) handleDeleteDataFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.DeleteDataFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal DeleteDataFile option: %w", err)
	}
	return instance.API.DeleteDataFile(ctx, option), nil
}

func (w *IPCHost) handleListDataFiles(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListDataFilesOption
	if raw := request.Params["option"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal ListDataFiles option: %w", err)
		}
	}
	return instance.API.ListDataFiles(ctx, option), nil
}

func (w *IPCHost) handleCopyFileToData(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.CopyFileToDataOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal CopyFileToData option: %w", err)
	}
	return instance.API.CopyFileToData(ctx, option), nil
}

func (w *IPCHost) handleEnsureDataFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.EnsureDataFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal EnsureDataFile option: %w", err)
	}
	return instance.API.EnsureDataFile(ctx, option), nil
}

func (w *IPCHost) handleSyncDataFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.SyncDataFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal SyncDataFile option: %w", err)
	}
	return instance.API.SyncDataFile(ctx, option), nil
}

func (w *IPCHost) handleOpenDataFile(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.OpenDataFileOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal OpenDataFile option: %w", err)
	}
	return instance.API.OpenDataFile(ctx, option), nil
}
