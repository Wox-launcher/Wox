package wasm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"wox/common"
	"wox/plugin"
	"wox/setting/definition"
	"wox/util"
)

type apiHandler func(p *WasmPlugin, ctx context.Context, api plugin.API, rawParams json.RawMessage) (any, error)

var apiHandlers = map[string]apiHandler{
	"AIChatStream":             handleAIChatStream,
	"RefreshGlance":            handleRefreshGlance,
	"HttpFetch":                handleHttpFetch,
	"HttpFetchBatch":           handleHttpFetchBatch,
	"StartHttpRequest":         handleStartHttpRequest,
	"CancelHttpRequest":        handleCancelHttpRequest,
	"GetHttpRequestStatus":     handleGetHttpRequestStatus,
	"RequestNetworkPermission": handleRequestNetworkPermission,
	"ListNetworkPermissions":   handleListNetworkPermissions,
	"RevokeNetworkPermission":  handleRevokeNetworkPermission,
	"OpenURL":                  handleOpenURL,

	"Log":            handleLog,
	"GetTranslation": handleGetTranslation,
	"MatchStrings":   handleMatchStrings,

	"GetSetting":   handleGetSetting,
	"SaveSetting":  handleSaveSetting,
	"SetSetting":   handleSetSetting,
	"ListSettings": handleListSettings,
	"SetSettings":  handleSetSettings,

	"ChangeQuery":             handleChangeQuery,
	"RefreshQuery":            handleRefreshQuery,
	"ShowApp":                 handleShowApp,
	"HideApp":                 handleHideApp,
	"IsVisible":               handleIsVisible,
	"PushResults":             handlePushResults,
	"GetUpdatableResult":      handleGetUpdatableResult,
	"UpdateResult":            handleUpdateResult,
	"RemoveResult":            handleRemoveResult,
	"UpdatePluginPreview":     handleUpdatePluginPreview,
	"UpdatePluginPreviewData": handleUpdatePluginPreviewData,

	"RegisterQueryCommands":    handleRegisterQueryCommands,
	"GetTriggerKeywords":       handleGetTriggerKeywords,
	"RegisterTriggerKeyword":   handleRegisterTriggerKeyword,
	"UnregisterTriggerKeyword": handleUnregisterTriggerKeyword,
	"GetPluginInfo":            handleGetPluginInfo,

	"ShowToastMsg":   handleShowToastMsg,
	"ShowToolbarMsg": handleShowToolbarMsg,
	"ClearToolbarMsg": func(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
		var params struct {
			ToolbarMsgId string `json:"toolbarMsgId"`
		}
		if err := unmarshalParams(raw, &params); err != nil {
			return nil, err
		}
		api.ClearToolbarMsg(ctx, params.ToolbarMsgId)
		return "", nil
	},
	"MarkAttentionRead": handleMarkAttentionRead,
	"PushAttention":     handlePushAttention,
	"GetThemeColors":    handleGetThemeColors,

	"Copy":                        handleCopy,
	"GetClipboardRevision":        handleGetClipboardRevision,
	"CopyIfUnchanged":             handleCopyIfUnchanged,
	"Paste":                       handlePaste,
	"ListQueryHotkeys":            handleListQueryHotkeys,
	"Confirm":                     handleConfirm,
	"PromptQueryHotkey":           handlePromptQueryHotkey,
	"Screenshot":                  handleScreenshot,
	"GetOSPermissionStatus":       handleGetOSPermissionStatus,
	"RequestOSPermission":         handleRequestOSPermission,
	"CreateWindow":                handleCreateWindow,
	"WindowShow":                  handleWindowOperation("WindowShow"),
	"WindowHide":                  handleWindowOperation("WindowHide"),
	"WindowClose":                 handleWindowOperation("WindowClose"),
	"WindowGetBounds":             handleWindowOperation("WindowGetBounds"),
	"WindowSaveFile":              handleWindowOperation("WindowSaveFile"),
	"WindowSetOptions":            handleWindowOperation("WindowSetOptions"),
	"WindowContentSet":            handleWindowOperation("WindowContentSet"),
	"WindowContentUpdate":         handleWindowOperation("WindowContentUpdate"),
	"WindowContentCommand":        handleWindowOperation("WindowContentCommand"),
	"CreateAlarm":                 handleCreateAlarm,
	"ClearAlarm":                  handleClearAlarm,
	"ClearAllAlarms":              handleClearAllAlarms,
	"GetAlarm":                    handleGetAlarm,
	"ListAlarms":                  handleListAlarms,
	"PlayAudio":                   handlePlayAudio,
	"ControlAudio":                handleControlAudio,
	"GetAudioState":               handleGetAudioState,
	"SpeakText":                   handleSpeakText,
	"StopSpeech":                  handleStopSpeech,
	"ListSpeechVoices":            handleListSpeechVoices,
	"ListPluginTools":             handleListPluginTools,
	"InvokePluginTool":            handleInvokePluginTool,
	"RegisterPluginTool":          handleRegisterPluginTool,
	"UnregisterPluginTool":        handleUnregisterPluginTool,
	"RegisterResultAction":        handleRegisterResultAction,
	"UnregisterResultAction":      handleUnregisterResultAction,
	"GetDataFolder":               handleGetDataFolder,
	"ReadDataFile":                handleReadDataFile,
	"WriteDataFile":               handleWriteDataFile,
	"DeleteDataFile":              handleDeleteDataFile,
	"ListDataFiles":               handleListDataFiles,
	"CopyFileToData":              handleCopyFileToData,
	"EnsureDataFile":              handleEnsureDataFile,
	"SyncDataFile":                handleSyncDataFile,
	"OpenDataFile":                handleOpenDataFile,
	"GetCacheFolder":              handleGetCacheFolder,
	"ReadCache":                   handleReadCache,
	"WriteCache":                  handleWriteCache,
	"DeleteCache":                 handleDeleteCache,
	"ListDir":                     handleListDir,
	"StatPath":                    handleStatPath,
	"ReadFile":                    handleReadFile,
	"OpenFolder":                  handleOpenFolder,
	"RequestFilesystemPermission": handleRequestFilesystemPermission,
	"ListFilesystemPermissions":   handleListFilesystemPermissions,
	"RevokeFilesystemPermission":  handleRevokeFilesystemPermission,
	"WriteFile":                   handleWriteFile,
	"CreateDir":                   handleCreateDir,
	"MovePath":                    handleMovePath,
	"DeletePath":                  handleDeletePath,
	"DBExec":                      handleDBExec,
	"DBQuery":                     handleDBQuery,
	"DBDelete":                    handleDBDelete,
	"DBRename":                    handleDBRename,
	"StartDownload":               handleStartDownload,
	"GetDownloadStatus":           handleGetDownloadStatus,
	"CancelDownload":              handleCancelDownload,
	"DeleteDownloadCache":         handleDeleteDownloadCache,
	"OpenArchive":                 handleOpenArchive,
	"ReadNextArchiveEntry":        handleReadNextArchiveEntry,
	"CloseArchive":                handleCloseArchive,

	"AcquireKeepAlive": handleAcquireKeepAlive,
	"ReleaseKeepAlive": handleReleaseKeepAlive,

	"OnSettingChanged": handleOnSettingChanged,

	"RegisterSettingPage":   handleRegisterSettingPage,
	"UnregisterSettingPage": handleUnregisterSettingPage,
	"UpdateSettingPage":     handleUpdateSettingPage,

	"OnGetDynamicSetting": handleOnGetDynamicSetting,
	"OnDeepLink":          handleOnDeepLink,
	"OnUnload":            handleOnUnload,
	"OnEnterPluginQuery":  handleOnEnterPluginQuery,
	"OnLeavePluginQuery":  handleOnLeavePluginQuery,
	"OnHotkey":            handleOnHotkey,
	"OnMRURestore":        handleOnMRURestore,
	"OnDragOut":           handleOnDragOut,
}

func (p *WasmPlugin) dispatchAPI(ctx context.Context, api plugin.API, req hostAPIRequest) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			result = nil
			err = fmt.Errorf("wox_api panic in %s: %v", req.Method, r)
		}
	}()
	if api == nil {
		return nil, fmt.Errorf("plugin API is not initialized")
	}
	handler, ok := apiHandlers[req.Method]
	if !ok {
		return nil, fmt.Errorf("unknown wox_api method %q", req.Method)
	}
	return handler(p, ctx, api, req.Params)
}

func unmarshalParams(raw json.RawMessage, out any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func handleHttpFetch(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.HttpFetchOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.HttpFetch(ctx, option), nil
}

func handleHttpFetchBatch(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.HttpFetchBatchOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.HttpFetchBatch(ctx, option), nil
}

func handleRequestNetworkPermission(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.NetworkPermissionRequestOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.RequestNetworkPermission(ctx, option), nil
}

func handleListNetworkPermissions(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ListNetworkPermissionsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ListNetworkPermissions(ctx, option), nil
}

func handleRevokeNetworkPermission(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.RevokeNetworkPermissionOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.RevokeNetworkPermission(ctx, option), nil
}

func handleOpenURL(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.OpenURLOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.OpenURL(ctx, option), nil
}

func handleLog(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		Level string `json:"level"`
		Msg   string `json:"msg"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	api.Log(ctx, params.Level, params.Msg)
	return "", nil
}

func handleGetTranslation(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		Key string `json:"key"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	return api.GetTranslation(ctx, params.Key), nil
}

func handleMatchStrings(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.MatchStringsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.MatchStrings(ctx, option), nil
}

func handleGetSetting(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		Key string `json:"key"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	return api.GetSetting(ctx, params.Key), nil
}

func handleSaveSetting(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		Key                string `json:"key"`
		Value              string `json:"value"`
		IsPlatformSpecific bool   `json:"isPlatformSpecific"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	api.SaveSetting(ctx, params.Key, params.Value, params.IsPlatformSpecific)
	return "", nil
}

func handleSetSetting(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.SetSettingOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.SetSetting(ctx, option), nil
}

func handleListSettings(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ListSettingsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ListSettings(ctx, option), nil
}

func handleSetSettings(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.SetSettingsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.SetSettings(ctx, option), nil
}

func handleChangeQuery(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var query common.PlainQuery
	if err := unmarshalParams(raw, &query); err != nil {
		return nil, err
	}
	api.ChangeQuery(ctx, query)
	return "", nil
}

func handleRefreshQuery(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param plugin.RefreshQueryParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	api.RefreshQuery(ctx, param)
	return "", nil
}

func handleShowApp(_ *WasmPlugin, ctx context.Context, api plugin.API, _ json.RawMessage) (any, error) {
	api.ShowApp(ctx)
	return "", nil
}

func handleHideApp(_ *WasmPlugin, ctx context.Context, api plugin.API, _ json.RawMessage) (any, error) {
	api.HideApp(ctx)
	return "", nil
}

func handleIsVisible(_ *WasmPlugin, ctx context.Context, api plugin.API, _ json.RawMessage) (any, error) {
	return api.IsVisible(ctx), nil
}

func handlePushResults(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		Query   plugin.Query         `json:"query"`
		Results []plugin.QueryResult `json:"results"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	host := &wasmPreviewHost{
		plugin:     p,
		generation: p.moduleGeneration.Load(),
		sessionID:  params.Query.SessionId,
		queryID:    params.Query.Id,
	}
	for i := range params.Results {
		host.bindRow(&params.Results[i].Preview)
	}
	return api.PushResults(ctx, params.Query, params.Results), nil
}

func handleGetUpdatableResult(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		ResultId string `json:"resultId"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	return api.GetUpdatableResult(ctx, params.ResultId), nil
}

func handleUpdateResult(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var result plugin.UpdatableResult
	if err := unmarshalParams(raw, &result); err != nil {
		return nil, err
	}
	if result.Preview != nil {
		host := &wasmPreviewHost{plugin: p, generation: p.moduleGeneration.Load()}
		host.bindRow(result.Preview)
	}
	return api.UpdateResult(ctx, result), nil
}

func handleRemoveResult(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.RemoveResultOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.RemoveResult(ctx, option), nil
}

func handleUpdatePluginPreview(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.UpdatePluginPreviewOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.UpdatePluginPreview(ctx, option), nil
}

func handleUpdatePluginPreviewData(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.UpdatePluginPreviewDataOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.UpdatePluginPreviewData(ctx, option), nil
}

func handleRegisterQueryCommands(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		Commands []plugin.MetadataCommand `json:"commands"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	api.RegisterQueryCommands(ctx, params.Commands)
	return "", nil
}

func handleGetTriggerKeywords(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.GetTriggerKeywordsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.GetTriggerKeywords(ctx, option), nil
}

func handleRegisterTriggerKeyword(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.RegisterTriggerKeywordOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.RegisterTriggerKeyword(ctx, option), nil
}

func handleUnregisterTriggerKeyword(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.UnregisterTriggerKeywordOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.UnregisterTriggerKeyword(ctx, option), nil
}

func handleGetPluginInfo(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.GetPluginInfoOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.GetPluginInfo(ctx, option), nil
}

func handleShowToastMsg(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var payload struct {
		Message string
		Title   string
		Action  *struct {
			Name        string
			ContextData common.ContextData
			CallbackId  string
		}
	}
	if err := unmarshalParams(raw, &payload); err != nil {
		return nil, err
	}
	option := plugin.ShowToastMsgOption{Message: payload.Message, Title: payload.Title}
	if payload.Action != nil {
		if payload.Action.CallbackId == "" {
			return plugin.ShowToastMsgResult{ErrMsg: "action callback is required"}, nil
		}
		call := p.bindSubscription()
		cbID := payload.Action.CallbackId
		invoke := func(cbCtx context.Context, run bool, data common.ContextData) {
			_, _ = call(cbCtx, "toastMsgAction", map[string]any{
				"CallbackId":  cbID,
				"Invoke":      run,
				"ContextData": data,
			})
		}
		option.Action = &plugin.ToastMsgAction{
			Name:        payload.Action.Name,
			ContextData: payload.Action.ContextData,
			Action:      func(cbCtx context.Context, act plugin.ToastMsgActionContext) { invoke(cbCtx, true, act.ContextData) },
			Release:     func() { invoke(util.NewTraceContext(), false, nil) },
		}
	}
	return api.ShowToastMsg(ctx, option), nil
}

func handleShowToolbarMsg(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var wire struct {
		plugin.ToolbarMsg
		HostSnapshotId string
	}
	if err := unmarshalParams(raw, &wire); err != nil {
		return nil, err
	}
	msg := wire.ToolbarMsg
	if id := wire.HostSnapshotId; id != "" {
		call := p.bindSubscription()
		msg.HostSnapshotId = id
		msg.ReleaseSnapshot = func(ctx context.Context) {
			_, _ = call(ctx, "retireToolbarSnapshot", map[string]any{"HostSnapshotId": id})
		}
	}
	api.ShowToolbarMsg(ctx, msg)
	return "", nil
}

// handleMarkAttentionRead accepts the same option object as the IPC hosts.
func handleMarkAttentionRead(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.MarkAttentionReadOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.MarkAttentionRead(ctx, option), nil
}

func handlePushAttention(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var req plugin.PushAttentionRequest
	if err := unmarshalParams(raw, &req); err != nil {
		return nil, err
	}
	api.PushAttention(ctx, req)
	return "", nil
}

func handleGetThemeColors(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.GetThemeColorsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.GetThemeColors(ctx, option), nil
}

func handleCopy(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params plugin.CopyParams
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	api.Copy(ctx, params)
	return "", nil
}

func handleGetClipboardRevision(_ *WasmPlugin, ctx context.Context, api plugin.API, _ json.RawMessage) (any, error) {
	return api.GetClipboardRevision(ctx, plugin.GetClipboardRevisionOption{}), nil
}

func handleCopyIfUnchanged(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.CopyIfUnchangedOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.CopyIfUnchanged(ctx, option), nil
}

func handlePaste(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.PasteOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.Paste(ctx, option), nil
}

func handleListQueryHotkeys(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ListQueryHotkeysOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ListQueryHotkeys(ctx, option), nil
}

// handleConfirm shares the interactive decision with native and IPC plugins.
func handleConfirm(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ConfirmOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.Confirm(ctx, option), nil
}

func handlePromptQueryHotkey(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.PromptQueryHotkeyOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.PromptQueryHotkey(ctx, option), nil
}

func handleScreenshot(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ScreenshotOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.Screenshot(ctx, option), nil
}

func handleGetOSPermissionStatus(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.OSPermissionOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.GetOSPermissionStatus(ctx, option), nil
}

func handleRequestOSPermission(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.OSPermissionOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.RequestOSPermission(ctx, option), nil
}

func handleCreateWindow(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var payload struct {
		plugin.CreateWindowOption
		CallbackID string `json:"CallbackID"`
	}
	if err := unmarshalParams(raw, &payload); err != nil {
		return nil, err
	}
	if payload.CallbackID != "" {
		call := p.bindSubscription()
		cbID := payload.CallbackID
		payload.OnEvent = func(eventCtx context.Context, event plugin.WindowEvent) {
			if p.closed.Load() {
				return
			}
			_, _ = call(eventCtx, "windowEvent", map[string]any{
				"CallbackID": cbID,
				"Event":      event,
			})
		}
		// APIImpl.CreateWindow invokes Release synchronously on factory error while callGate is held,
		// so dispatch the guest cleanup asynchronously to avoid re-entering callGate.
		payload.Release = func() {
			util.Go(util.NewTraceContext(), "release wasm window callback", func() {
				if p.closed.Load() {
					return
				}
				_, _ = call(context.Background(), "windowEvent", map[string]any{
					"CallbackID": cbID,
					"Release":    true,
				})
			})
		}
	}
	return api.CreateWindow(ctx, payload.CreateWindowOption), nil
}

func handleWindowOperation(method string) apiHandler {
	return func(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
		var payload struct {
			WindowID string          `json:"windowID"`
			Option   json.RawMessage `json:"option"`
		}
		if err := unmarshalParams(raw, &payload); err != nil {
			return nil, err
		}
		owner, ok := api.(interface {
			PluginWindowByID(string) (*plugin.PluginWindow, bool)
		})
		if !ok {
			return nil, errors.New("window API unavailable")
		}
		window, found := owner.PluginWindowByID(payload.WindowID)
		if !found {
			if method == "WindowClose" {
				return plugin.WindowCloseResult{WindowResult: plugin.WindowResult{Success: true}}, nil
			}
			return plugin.WindowResult{ErrMsg: "window not found"}, nil
		}
		switch method {
		case "WindowShow":
			var o plugin.WindowShowOption
			if err := unmarshalParams(payload.Option, &o); err != nil {
				return nil, err
			}
			return window.Show(ctx, o), nil
		case "WindowHide":
			var o plugin.WindowHideOption
			if err := unmarshalParams(payload.Option, &o); err != nil {
				return nil, err
			}
			return window.Hide(ctx, o), nil
		case "WindowClose":
			var o plugin.WindowCloseOption
			if err := unmarshalParams(payload.Option, &o); err != nil {
				return nil, err
			}
			return window.Close(ctx, o), nil
		case "WindowGetBounds":
			var o plugin.WindowGetBoundsOption
			if err := unmarshalParams(payload.Option, &o); err != nil {
				return nil, err
			}
			return window.GetBounds(ctx, o), nil
		case "WindowSaveFile":
			var o plugin.WindowSaveFileOption
			if err := unmarshalParams(payload.Option, &o); err != nil {
				return nil, err
			}
			return window.SaveFile(ctx, o), nil
		case "WindowSetOptions":
			var o plugin.WindowSetOptionsOption
			if err := unmarshalParams(payload.Option, &o); err != nil {
				return nil, err
			}
			return window.SetOptions(ctx, o), nil
		case "WindowContentSet":
			var o plugin.WindowContentSetOption
			if err := unmarshalParams(payload.Option, &o); err != nil {
				return nil, err
			}
			return window.Content.Set(ctx, o), nil
		case "WindowContentUpdate":
			var o plugin.WindowContentUpdateOption
			if err := unmarshalParams(payload.Option, &o); err != nil {
				return nil, err
			}
			return window.Content.Update(ctx, o), nil
		case "WindowContentCommand":
			var o plugin.WindowContentCommandOption
			if err := unmarshalParams(payload.Option, &o); err != nil {
				return nil, err
			}
			return window.Content.Command(ctx, o), nil
		}
		return nil, fmt.Errorf("unknown window operation %q", method)
	}
}

func handleCreateAlarm(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.CreateAlarmOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.CreateAlarm(ctx, option), nil
}

func handleClearAlarm(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ClearAlarmOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ClearAlarm(ctx, option), nil
}

func handleClearAllAlarms(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ClearAllAlarmsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ClearAllAlarms(ctx, option), nil
}

func handleGetAlarm(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.GetAlarmOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.GetAlarm(ctx, option), nil
}

func handleListAlarms(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ListAlarmsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ListAlarms(ctx, option), nil
}

func handlePlayAudio(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var payload struct {
		plugin.PlayAudioOption
		CallbackId string `json:"CallbackId"`
	}
	if err := unmarshalParams(raw, &payload); err != nil {
		return nil, err
	}
	if payload.CallbackId != "" {
		call := p.bindSubscription()
		cbID := payload.CallbackId
		payload.PlayAudioOption.OnEvent = func(cbCtx context.Context, ev plugin.AudioEvent) {
			_, _ = call(cbCtx, "onAudioEvent", map[string]any{
				"CallbackId": cbID,
				"Event":      ev,
			})
		}
	}
	return api.PlayAudio(ctx, payload.PlayAudioOption), nil
}

func handleControlAudio(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ControlAudioOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ControlAudio(ctx, option), nil
}

func handleGetAudioState(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.GetAudioStateOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.GetAudioState(ctx, option), nil
}

// handleSpeakText wires the optional guest lifecycle callback to the speech task.
func handleSpeakText(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		plugin.SpeakTextOption
		CallbackID string `json:"CallbackID"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	option := params.SpeakTextOption
	if params.CallbackID != "" {
		callbackID := params.CallbackID
		call := p.bindSubscription()
		option.OnEvent = func(cbCtx context.Context, ev plugin.SpeechEvent) {
			_, _ = call(cbCtx, "speechEvent", map[string]any{"CallbackID": callbackID, "Event": ev})
		}
	}
	return api.SpeakText(ctx, option), nil
}

func handleStopSpeech(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.StopSpeechOption
	if len(raw) > 0 && string(raw) != "null" {
		if err := unmarshalParams(raw, &option); err != nil {
			return nil, err
		}
	}
	return api.StopSpeech(ctx, option), nil
}

func handleListSpeechVoices(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ListSpeechVoicesOption
	if len(raw) > 0 && string(raw) != "null" {
		if err := unmarshalParams(raw, &option); err != nil {
			return nil, err
		}
	}
	return api.ListSpeechVoices(ctx, option), nil
}

func handleListDir(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ListDirOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ListDir(ctx, option), nil
}

func handleStatPath(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.StatPathOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.StatPath(ctx, option), nil
}

func handleReadFile(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ReadFileOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ReadFile(ctx, option), nil
}

func handleOpenFolder(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.OpenFolderOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.OpenFolder(ctx, option), nil
}

func handleRequestFilesystemPermission(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.FilesystemPermissionRequestOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.RequestFilesystemPermission(ctx, option), nil
}

func handleListFilesystemPermissions(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ListFilesystemPermissionsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ListFilesystemPermissions(ctx, option), nil
}

func handleRevokeFilesystemPermission(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.RevokeFilesystemPermissionOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.RevokeFilesystemPermission(ctx, option), nil
}

func handleWriteFile(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.WriteFileOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.WriteFile(ctx, option), nil
}

func handleCreateDir(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.CreateDirOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.CreateDir(ctx, option), nil
}

func handleMovePath(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.MovePathOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.MovePath(ctx, option), nil
}

func handleDeletePath(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.DeletePathOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.DeletePath(ctx, option), nil
}

func handleDBExec(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.DBExecOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.DBExec(ctx, option), nil
}

func handleDBQuery(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.DBQueryOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.DBQuery(ctx, option), nil
}

func handleDBDelete(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.DBDeleteOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.DBDelete(ctx, option), nil
}

func handleDBRename(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.DBRenameOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.DBRename(ctx, option), nil
}

// handleStartDownload wires the optional guest progress callback to the download job.
func handleStartDownload(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		plugin.StartDownloadOption
		CallbackID string `json:"CallbackID"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	option := params.StartDownloadOption
	if params.CallbackID != "" {
		callbackID := params.CallbackID
		call := p.bindSubscription()
		option.OnProgress = func(cbCtx context.Context, status plugin.DownloadStatus) bool {
			raw, err := call(cbCtx, "downloadProgress", map[string]any{"CallbackID": callbackID, "Status": status})
			var out struct{ Continue bool }
			return err == nil && json.Unmarshal(raw, &out) == nil && out.Continue
		}
	}
	return api.StartDownload(ctx, option), nil
}

// handleStartHttpRequest wires the optional guest streaming callback to the HTTP request job.
func handleStartHttpRequest(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		plugin.StartHttpRequestOption
		CallbackID string `json:"CallbackID"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	option := params.StartHttpRequestOption
	if params.CallbackID != "" {
		callbackID := params.CallbackID
		call := p.bindSubscription()
		option.OnEvent = func(cbCtx context.Context, ev plugin.HttpRequestEvent) bool {
			raw, err := call(cbCtx, "httpRequestEvent", map[string]any{"CallbackID": callbackID, "Event": ev})
			var out struct{ Continue bool }
			return err == nil && json.Unmarshal(raw, &out) == nil && out.Continue
		}
	}
	return api.StartHttpRequest(ctx, option), nil
}

func handleCancelHttpRequest(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.CancelHttpRequestOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.CancelHttpRequest(ctx, option), nil
}

func handleGetHttpRequestStatus(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.GetHttpRequestStatusOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.GetHttpRequestStatus(ctx, option), nil
}

func handleGetDownloadStatus(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.GetDownloadStatusOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.GetDownloadStatus(ctx, option), nil
}

func handleCancelDownload(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.CancelDownloadOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.CancelDownload(ctx, option), nil
}

func handleDeleteDownloadCache(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.DeleteDownloadCacheOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.DeleteDownloadCache(ctx, option), nil
}

func handleOpenArchive(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.OpenArchiveOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.OpenArchive(ctx, option), nil
}

func handleReadNextArchiveEntry(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option struct {
		plugin.ReadNextArchiveEntryOption
		RawBuffer bool `json:"RawBuffer,omitempty"`
	}
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	if option.RawBuffer && !option.Binary {
		if apiImpl, ok := api.(interface {
			ReadNextArchiveEntryRaw(context.Context, plugin.ReadNextArchiveEntryOption) (plugin.ReadNextArchiveEntryResult, []byte)
		}); ok {
			meta, rawBytes := apiImpl.ReadNextArchiveEntryRaw(ctx, option.ReadNextArchiveEntryOption)
			if !meta.Success || meta.EOF || len(rawBytes) == 0 {
				return meta, nil
			}
			if len(rawBytes) > maxABIPayloadBytes {
				return plugin.ReadNextArchiveEntryResult{ErrMsg: fmt.Sprintf("archive entry exceeds %d bytes", maxABIPayloadBytes)}, nil
			}
			ptr, err := p.guestAlloc(ctx, uint32(len(rawBytes)))
			if err != nil {
				return plugin.ReadNextArchiveEntryResult{ErrMsg: err.Error()}, nil
			}
			if !p.mod.Memory().Write(ptr, rawBytes) {
				p.guestFree(ptr, uint32(len(rawBytes)))
				return plugin.ReadNextArchiveEntryResult{ErrMsg: "failed to write archive entry into wasm memory"}, nil
			}
			if inst := plugin.GetPluginManager().GetPluginInstanceById(p.metadata.Id); inst != nil {
				inst.RecordABITransfer(uint64(len(rawBytes)))
			}
			return struct {
				Success   bool   `json:"Success"`
				EOF       bool   `json:"EOF,omitempty"`
				Name      string `json:"Name,omitempty"`
				Size      int64  `json:"Size,omitempty"`
				Truncated bool   `json:"Truncated,omitempty"`
				ErrMsg    string `json:"ErrMsg,omitempty"`
				RawPtr    uint32 `json:"RawPtr,omitempty"`
				RawLen    uint32 `json:"RawLen,omitempty"`
			}{
				Success:   meta.Success,
				Name:      meta.Name,
				Size:      meta.Size,
				Truncated: meta.Truncated,
				RawPtr:    ptr,
				RawLen:    uint32(len(rawBytes)),
			}, nil
		}
	}
	return api.ReadNextArchiveEntry(ctx, option.ReadNextArchiveEntryOption), nil
}

func handleCloseArchive(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.CloseArchiveOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.CloseArchive(ctx, option), nil
}

func handleListPluginTools(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ListPluginToolsOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ListPluginTools(ctx, option), nil
}

func handleInvokePluginTool(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.InvokePluginToolOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.InvokePluginTool(ctx, option), nil
}

func handleGetDataFolder(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.GetDataFolderOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.GetDataFolder(ctx, option), nil
}

func handleReadDataFile(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ReadDataFileOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ReadDataFile(ctx, option), nil
}

func handleWriteDataFile(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.WriteDataFileOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.WriteDataFile(ctx, option), nil
}

func handleDeleteDataFile(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.DeleteDataFileOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.DeleteDataFile(ctx, option), nil
}

func handleListDataFiles(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ListDataFilesOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ListDataFiles(ctx, option), nil
}

func handleCopyFileToData(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.CopyFileToDataOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.CopyFileToData(ctx, option), nil
}

func handleEnsureDataFile(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.EnsureDataFileOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.EnsureDataFile(ctx, option), nil
}

func handleSyncDataFile(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.SyncDataFileOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.SyncDataFile(ctx, option), nil
}

func handleOpenDataFile(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.OpenDataFileOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.OpenDataFile(ctx, option), nil
}

func handleRegisterPluginTool(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var payload struct {
		Tool       plugin.PluginToolDescriptor
		CallbackId string
	}
	if err := unmarshalParams(raw, &payload); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	return api.RegisterPluginTool(ctx, plugin.RegisterPluginToolOption{
		Tool: payload.Tool,
		Handler: func(cbCtx context.Context, opt plugin.InvokePluginToolHandlerOption) plugin.InvokePluginToolHandlerResult {
			resRaw, err := call(cbCtx, "onInvokePluginTool", map[string]any{
				"CallbackId": payload.CallbackId,
				"Arguments":  opt.Arguments,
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
			if len(resRaw) > 0 && string(resRaw) != "null" {
				if jsonErr := json.Unmarshal(resRaw, &out); jsonErr != nil {
					return plugin.InvokePluginToolHandlerResult{
						Error: &plugin.PluginToolError{
							Code:    plugin.PluginToolErrorInvalidOutput,
							Message: jsonErr.Error(),
						},
					}
				}
			}
			return out
		},
	}), nil
}

func handleUnregisterPluginTool(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.UnregisterPluginToolOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.UnregisterPluginTool(ctx, option), nil
}

func handleRegisterResultAction(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var payload struct {
		Action     plugin.ResultActionDescriptor
		CallbackId string
	}
	if err := unmarshalParams(raw, &payload); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	option := plugin.RegisterResultActionOption{Action: payload.Action}
	if payload.Action.Type == plugin.QueryResultActionTypeForm {
		option.OnSubmit = func(cbCtx context.Context, subject plugin.ResultFormActionContext) {
			_, _ = call(cbCtx, "onSubmitResultActionForm", map[string]any{
				"CallbackId":    payload.CallbackId,
				"ActionContext": subject,
			})
		}
	} else {
		option.Handler = func(cbCtx context.Context, subject plugin.ResultActionContext) {
			_, _ = call(cbCtx, "onExecuteResultAction", map[string]any{
				"CallbackId":    payload.CallbackId,
				"ActionContext": subject,
			})
		}
	}
	return api.RegisterResultAction(ctx, option), nil
}

func handleUnregisterResultAction(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.UnregisterResultActionOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.UnregisterResultAction(ctx, option), nil
}

func handleGetCacheFolder(_ *WasmPlugin, ctx context.Context, api plugin.API, _ json.RawMessage) (any, error) {
	return api.GetCacheFolder(ctx), nil
}

func handleReadCache(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ReadCacheOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ReadCache(ctx, option), nil
}

func handleWriteCache(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.WriteCacheOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.WriteCache(ctx, option), nil
}

func handleDeleteCache(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.DeleteCacheOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.DeleteCache(ctx, option), nil
}

func handleAcquireKeepAlive(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.AcquireKeepAliveOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.AcquireKeepAlive(ctx, option), nil
}

func handleReleaseKeepAlive(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.ReleaseKeepAliveOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.ReleaseKeepAlive(ctx, option), nil
}

type callbackIDParam struct {
	CallbackId string `json:"callbackId"`
}

func handleOnSettingChanged(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	api.OnSettingChanged(ctx, func(cbCtx context.Context, key, value string) {
		// A committed write outlives its caller. The subscription still checks the host and module generation.
		eventCtx, cancel := context.WithTimeout(context.WithoutCancel(cbCtx), 30*time.Second)
		defer cancel()
		_, _ = call(eventCtx, "onPluginSettingChange", map[string]string{
			"CallbackId": param.CallbackId,
			"Key":        key,
			"Value":      value,
		})
	})
	return "", nil
}

func handleOnGetDynamicSetting(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	api.OnGetDynamicSetting(ctx, func(cbCtx context.Context, key string) definition.PluginSettingDefinitionItem {
		res, err := call(cbCtx, "onGetDynamicSetting", map[string]string{
			"CallbackId": param.CallbackId,
			"Key":        key,
		})
		if err != nil || len(res) == 0 || string(res) == "null" {
			return definition.PluginSettingDefinitionItem{}
		}
		var item definition.PluginSettingDefinitionItem
		if jsonErr := json.Unmarshal(res, &item); jsonErr != nil {
			return definition.PluginSettingDefinitionItem{}
		}
		return item
	})
	return "", nil
}

func handleOnDeepLink(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	api.OnDeepLink(ctx, func(cbCtx context.Context, args map[string]string) {
		_, _ = call(cbCtx, "onDeepLink", map[string]any{
			"CallbackId": param.CallbackId,
			"Arguments":  args,
		})
	})
	return "", nil
}

func handleOnUnload(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	api.OnUnload(ctx, func(cbCtx context.Context) {
		_, _ = call(cbCtx, "onUnload", map[string]string{"CallbackId": param.CallbackId})
	})
	return "", nil
}

func handleOnEnterPluginQuery(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	api.OnEnterPluginQuery(ctx, func(cbCtx context.Context) {
		_, _ = call(cbCtx, "onEnterPluginQuery", map[string]string{"CallbackId": param.CallbackId})
	})
	return "", nil
}

func handleOnLeavePluginQuery(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	api.OnLeavePluginQuery(ctx, func(cbCtx context.Context) {
		_, _ = call(cbCtx, "onLeavePluginQuery", map[string]string{"CallbackId": param.CallbackId})
	})
	return "", nil
}

func handleOnHotkey(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	return api.OnHotkey(ctx, plugin.OnHotkeyOption{
		Callback: func(cbCtx context.Context, event plugin.HotkeyEvent) {
			_, _ = call(cbCtx, "hotkeyEvent", map[string]any{
				"CallbackId": param.CallbackId,
				"Event":      event,
			})
		},
	}), nil
}

func handleOnMRURestore(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	api.OnMRURestore(ctx, func(cbCtx context.Context, data plugin.MRUData) (*plugin.QueryResult, error) {
		res, err := call(cbCtx, "onMRURestore", map[string]any{
			"CallbackId": param.CallbackId,
			"MRUData":    data,
			"ResultId":   data.RestoredResultID,
		})
		if err != nil || len(res) == 0 || string(res) == "null" {
			return nil, err
		}
		var qr plugin.QueryResult
		if jsonErr := json.Unmarshal(res, &qr); jsonErr != nil {
			return nil, jsonErr
		}
		return &qr, nil
	})
	return "", nil
}

func handleOnDragOut(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	call := p.bindSubscription()
	return api.OnDragOut(ctx, plugin.DragOutListenOption{
		Callback: func(cbCtx context.Context, event plugin.DragOutEvent) {
			_, _ = call(cbCtx, "onDragOut", map[string]any{
				"CallbackId": param.CallbackId,
				"Event":      event,
			})
		},
	}), nil
}

// handleAIChatStream keeps the stream alive after the initiating guest call returns.
func handleAIChatStream(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var request struct {
		CallbackId    string
		Model         common.Model
		Conversations []common.Conversation
		Options       struct {
			ThinkingMode common.ChatThinkingMode
			LoopPolicy   common.LoopPolicy
		}
	}
	if err := unmarshalParams(raw, &request); err != nil {
		return nil, err
	}
	if request.CallbackId == "" {
		return nil, errors.New("AIChatStream requires CallbackId")
	}
	// Providers resolve local images outside WASI. Only pass content already available to the guest.
	for _, message := range request.Conversations {
		for _, image := range message.Images {
			if image.ImageType != common.WoxImageTypeBase64 && image.ImageType != common.WoxImageTypeUrl {
				return nil, errors.New("AIChatStream requires inline or URL images")
			}
		}
		for _, attachment := range message.Attachments {
			if attachment.Kind != common.AIChatAttachmentQuote {
				return nil, errors.New("AIChatStream supports only quote attachments")
			}
		}
	}
	// Tool executors and debug traces are owned by Core and cannot cross the guest boundary.
	options := common.ChatOptions{ThinkingMode: request.Options.ThinkingMode, LoopPolicy: request.Options.LoopPolicy}
	call := p.bindSubscription()
	streamCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(p.hostCtx, cancel)
	finish := func() {
		stop()
		cancel()
	}
	err := api.AIChatStream(streamCtx, request.Model, request.Conversations, options, func(event common.ChatStreamData) {
		_, callErr := call(streamCtx, "onAIChatStream", map[string]any{"CallbackId": request.CallbackId, "Event": event})
		if callErr != nil || event.Status == common.ChatStreamStatusFinished || event.Status == common.ChatStreamStatusError {
			finish()
		}
	})
	if err != nil {
		finish()
		return nil, err
	}
	return "", nil
}

func handleRefreshGlance(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var request struct{ Ids []string }
	if err := unmarshalParams(raw, &request); err != nil {
		return nil, err
	}
	api.RefreshGlance(ctx, request.Ids)
	return "", nil
}
