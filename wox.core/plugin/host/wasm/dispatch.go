package wasm

import (
	"context"
	"encoding/json"
	"fmt"
	"wox/common"
	"wox/plugin"
	"wox/setting/definition"
	"wox/util"
)

type apiHandler func(p *WasmPlugin, ctx context.Context, api plugin.API, rawParams json.RawMessage) (any, error)

var apiHandlers = map[string]apiHandler{
	"HttpFetch":      handleHttpFetch,
	"HttpFetchBatch": handleHttpFetchBatch,
	"OpenURL":        handleOpenURL,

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
	"PushAttention":  handlePushAttention,
	"GetThemeColors": handleGetThemeColors,

	"Copy":                  handleCopy,
	"Screenshot":            handleScreenshot,
	"GetOSPermissionStatus": handleGetOSPermissionStatus,
	"RequestOSPermission":   handleRequestOSPermission,
	"CreateWindow":          handleCreateWindow,
	"ListPluginTools":       handleListPluginTools,
	"InvokePluginTool":      handleInvokePluginTool,
	"GetDataFolder":         handleGetDataFolder,
	"GetCacheFolder":        handleGetCacheFolder,
	"ReadCache":             handleReadCache,
	"WriteCache":            handleWriteCache,
	"DeleteCache":           handleDeleteCache,

	"AcquireKeepAlive": handleAcquireKeepAlive,
	"ReleaseKeepAlive": handleReleaseKeepAlive,

	"OnSettingChanged":    handleOnSettingChanged,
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

func handlePushResults(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct {
		Query   plugin.Query         `json:"query"`
		Results []plugin.QueryResult `json:"results"`
	}
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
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

func handleUpdateResult(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var result plugin.UpdatableResult
	if err := unmarshalParams(raw, &result); err != nil {
		return nil, err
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
		cbID := payload.Action.CallbackId
		invoke := func(cbCtx context.Context, run bool, data common.ContextData) {
			_, _ = p.callGuest(cbCtx, "toastMsgAction", map[string]any{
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

func handleShowToolbarMsg(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var msg plugin.ToolbarMsg
	if err := unmarshalParams(raw, &msg); err != nil {
		return nil, err
	}
	api.ShowToolbarMsg(ctx, msg)
	return "", nil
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

func handleCreateWindow(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var option plugin.CreateWindowOption
	if err := unmarshalParams(raw, &option); err != nil {
		return nil, err
	}
	return api.CreateWindow(ctx, option), nil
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
	api.OnSettingChanged(ctx, func(cbCtx context.Context, key, value string) {
		_, _ = p.callGuest(cbCtx, "onPluginSettingChange", map[string]string{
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
	api.OnGetDynamicSetting(ctx, func(cbCtx context.Context, key string) definition.PluginSettingDefinitionItem {
		res, err := p.callGuest(cbCtx, "onGetDynamicSetting", map[string]string{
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
	api.OnDeepLink(ctx, func(cbCtx context.Context, args map[string]string) {
		_, _ = p.callGuest(cbCtx, "onDeepLink", map[string]any{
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
	api.OnUnload(ctx, func(cbCtx context.Context) {
		_, _ = p.callGuest(cbCtx, "onUnload", map[string]string{"CallbackId": param.CallbackId})
	})
	return "", nil
}

func handleOnEnterPluginQuery(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	api.OnEnterPluginQuery(ctx, func(cbCtx context.Context) {
		_, _ = p.callGuest(cbCtx, "onEnterPluginQuery", map[string]string{"CallbackId": param.CallbackId})
	})
	return "", nil
}

func handleOnLeavePluginQuery(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	api.OnLeavePluginQuery(ctx, func(cbCtx context.Context) {
		_, _ = p.callGuest(cbCtx, "onLeavePluginQuery", map[string]string{"CallbackId": param.CallbackId})
	})
	return "", nil
}

func handleOnHotkey(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var param callbackIDParam
	if err := unmarshalParams(raw, &param); err != nil {
		return nil, err
	}
	return api.OnHotkey(ctx, plugin.OnHotkeyOption{
		Callback: func(cbCtx context.Context, event plugin.HotkeyEvent) {
			_, _ = p.callGuest(cbCtx, "hotkeyEvent", map[string]any{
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
	api.OnMRURestore(ctx, func(cbCtx context.Context, data plugin.MRUData) (*plugin.QueryResult, error) {
		res, err := p.callGuest(cbCtx, "onMRURestore", map[string]any{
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
	return api.OnDragOut(ctx, plugin.DragOutListenOption{
		Callback: func(cbCtx context.Context, event plugin.DragOutEvent) {
			_, _ = p.callGuest(cbCtx, "onDragOut", map[string]any{
				"CallbackId": param.CallbackId,
				"Event":      event,
			})
		},
	}), nil
}
