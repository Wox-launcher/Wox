package host

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"wox/common"
	"wox/plugin"
	"wox/util"
	"wox/util/diagnostic"
)

// handleHideApp adapts the HideApp wire call to the plugin API.
func (w *IPCHost) handleHideApp(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	pluginInstance.API.HideApp(ctx)
	return "", nil
}

// handleShowApp adapts the ShowApp wire call to the plugin API.
func (w *IPCHost) handleShowApp(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	pluginInstance.API.ShowApp(ctx)
	return "", nil
}

// handleIsVisible adapts the IsVisible wire call to the plugin API.
func (w *IPCHost) handleIsVisible(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	result := pluginInstance.API.IsVisible(ctx)
	return result, nil
}

// handleCopy adapts the Copy wire call to the plugin API.
func (w *IPCHost) handleCopy(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var params plugin.CopyParams
	params.Type = plugin.CopyType(request.Params["type"])
	params.Text = request.Params["text"]

	if woxImageStr, exists := request.Params["woxImage"]; exists {
		// wox image is empty, skip unmarshalling
		if strings.TrimSpace(woxImageStr) == "" {
			pluginInstance.API.Copy(ctx, params)
			return "", nil
		}

		var woxImage common.WoxImage
		if err := json.Unmarshal([]byte(woxImageStr), &woxImage); err != nil {
			util.GetLogger().Error(ctx, fmt.Sprintf("failed to unmarshal woxImage: %s", diagnostic.ErrorKind(err)))
		} else {
			params.WoxImage = &woxImage
		}
	}

	pluginInstance.API.Copy(ctx, params)
	return "", nil
}

// handleGetClipboardRevision returns an opaque monotonic clipboard revision token.
func (w *IPCHost) handleGetClipboardRevision(ctx context.Context, pluginInstance *plugin.Instance, _ JsonRpcRequest) (any, error) {
	return pluginInstance.API.GetClipboardRevision(ctx, plugin.GetClipboardRevisionOption{}), nil
}

// handleCopyIfUnchanged conditionally writes text or an image if the clipboard revision matches.
func (w *IPCHost) handleCopyIfUnchanged(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.CopyIfUnchangedOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("invalid copyIfUnchanged option: %w", err)
	}
	return pluginInstance.API.CopyIfUnchanged(ctx, option), nil
}

// handlePaste decodes text or image content sent by the plugin.
func (w *IPCHost) handlePaste(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.PasteOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("invalid paste option: %w", err)
	}
	return pluginInstance.API.Paste(ctx, option), nil
}

func (w *IPCHost) handleListQueryHotkeys(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ListQueryHotkeysOption
	if optionStr, exists := request.Params["option"]; exists && strings.TrimSpace(optionStr) != "" {
		if err := json.Unmarshal([]byte(optionStr), &option); err != nil {
			return nil, fmt.Errorf("invalid list query hotkeys option: %w", err)
		}
	}
	return pluginInstance.API.ListQueryHotkeys(ctx, option), nil
}

// handleConfirm waits for a choice in the caller's launcher session.
func (w *IPCHost) handleConfirm(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ConfirmOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, err
	}
	return instance.API.Confirm(ctx, option), nil
}

func (w *IPCHost) handlePromptQueryHotkey(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.PromptQueryHotkeyOption
	if err := json.Unmarshal([]byte(request.Params["option"]), &option); err != nil {
		return nil, fmt.Errorf("invalid prompt query hotkey option: %w", err)
	}
	return pluginInstance.API.PromptQueryHotkey(ctx, option), nil
}

// handleScreenshot adapts the Screenshot wire call to the plugin API.
func (w *IPCHost) handleScreenshot(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.ScreenshotOption
	if optionStr, exists := request.Params["option"]; exists && strings.TrimSpace(optionStr) != "" {
		// The public plugin API keeps screenshot options in a single JSON object so new fields
		// can be added without growing the RPC method signature for every SDK runtime.
		if err := json.Unmarshal([]byte(optionStr), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal screenshot option: %w", err)
		}
	}

	result := pluginInstance.API.Screenshot(ctx, option)
	return result, nil
}

// handleGetCacheFolder adapts the GetCacheFolder wire call to the plugin API.
func (w *IPCHost) handleGetCacheFolder(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	result := pluginInstance.API.GetCacheFolder(ctx)
	return result, nil
}

// handleGetThemeColors adapts the GetThemeColors wire call to the plugin API.
func (w *IPCHost) handleGetThemeColors(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var option plugin.GetThemeColorsOption
	if optionStr, exists := request.Params["option"]; exists && strings.TrimSpace(optionStr) != "" {
		if err := json.Unmarshal([]byte(optionStr), &option); err != nil {
			return nil, fmt.Errorf("failed to unmarshal theme colors option: %w", err)
		}
	}
	result := pluginInstance.API.GetThemeColors(ctx, option)
	return result, nil
}

// handleNotify preserves the legacy wire method while always displaying a toast.
func (w *IPCHost) handleNotify(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	message, err := requirePluginParam(request.Params, "message")
	if err != nil {
		return nil, err
	}
	pluginInstance.API.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: message})
	return "", nil
}

// handleShowToastMsg converts a host-owned callback ID into a one-shot proxy.
func (w *IPCHost) handleShowToastMsg(ctx context.Context, instance *plugin.Instance, request JsonRpcRequest) (any, error) {
	var payload struct {
		Message string
		Title   string
		Action  *struct {
			Name        string
			ContextData common.ContextData
			CallbackId  string
		}
	}
	if err := json.Unmarshal([]byte(request.Params["option"]), &payload); err != nil {
		return nil, fmt.Errorf("invalid toast option: %w", err)
	}
	option := plugin.ShowToastMsgOption{Message: payload.Message, Title: payload.Title}
	if payload.Action != nil {
		if payload.Action.CallbackId == "" {
			return plugin.ShowToastMsgResult{ErrMsg: "action callback is required"}, nil
		}
		id := payload.Action.CallbackId
		invoke := func(ctx context.Context, run bool, data common.ContextData) {
			_, err := w.invokeMethod(ctx, instance.Metadata, "toastMsgAction", map[string]string{"CallbackId": id, "Invoke": fmt.Sprint(run), "ContextData": data.Marshal()})
			if err != nil {
				util.GetLogger().Debug(ctx, "toast callback delivery failed: "+err.Error())
				if run {
					_, _ = w.invokeMethod(util.NewTraceContext(), instance.Metadata, "toastMsgAction", map[string]string{"CallbackId": id, "Invoke": "false"})
				}
			}
		}
		option.Action = &plugin.ToastMsgAction{Name: payload.Action.Name, ContextData: payload.Action.ContextData,
			Action:  func(ctx context.Context, action plugin.ToastMsgActionContext) { invoke(ctx, true, action.ContextData) },
			Release: func() { invoke(util.NewTraceContext(), false, nil) },
		}
	}
	return instance.API.ShowToastMsg(ctx, option), nil
}

// handlePushAttention adapts the PushAttention wire call to the plugin API.
func (w *IPCHost) handlePushAttention(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	rawRequest, err := requirePluginParam(request.Params, "request")
	if err != nil {
		return nil, err
	}

	var attentionRequest plugin.PushAttentionRequest
	if err := json.Unmarshal([]byte(rawRequest), &attentionRequest); err != nil {
		return nil, fmt.Errorf("failed to unmarshal push attention request: %w", err)
	}

	pluginInstance.API.PushAttention(ctx, attentionRequest)
	return "", nil
}

// handleMarkAttentionRead decodes the SDK option for the calling plugin.
func (w *IPCHost) handleMarkAttentionRead(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	raw, err := requirePluginParam(request.Params, "option")
	if err != nil {
		return nil, err
	}
	var option plugin.MarkAttentionReadOption
	if err := json.Unmarshal([]byte(raw), &option); err != nil {
		return nil, fmt.Errorf("failed to unmarshal mark attention read option: %w", err)
	}
	return pluginInstance.API.MarkAttentionRead(ctx, option), nil
}

// toolbarMsgWire keeps the transport-only callback snapshot out of JSON plugin payloads.
type toolbarMsgWire struct {
	plugin.ToolbarMsg
	HostSnapshotId string `json:"HostSnapshotId"`
}

// handleShowToolbarMsg adapts the ShowToolbarMsg wire call to the plugin API.
func (w *IPCHost) handleShowToolbarMsg(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	rawMsg, err := requirePluginParam(request.Params, "msg")
	if err != nil {
		return nil, err
	}

	var wire toolbarMsgWire
	if err := json.Unmarshal([]byte(rawMsg), &wire); err != nil {
		return nil, fmt.Errorf("failed to unmarshal toolbar msg: %w", err)
	}
	msg := wire.ToolbarMsg
	if request.Params["managedToolbar"] == "true" {
		msg.HostSnapshotId = wire.HostSnapshotId
	}

	pluginInstance.API.ShowToolbarMsg(ctx, msg)
	return "", nil
}

// handleClearToolbarMsg adapts the ClearToolbarMsg wire call to the plugin API.
func (w *IPCHost) handleClearToolbarMsg(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	toolbarMsgId, err := requirePluginParam(request.Params, "toolbarMsgId")
	if err != nil {
		return nil, err
	}
	pluginInstance.API.ClearToolbarMsg(ctx, toolbarMsgId)
	return "", nil
}

// handleLog adapts the Log wire call to the plugin API.
func (w *IPCHost) handleLog(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	msg, err := requirePluginParam(request.Params, "msg")
	if err != nil {
		return nil, err
	}
	level, err := requirePluginParam(request.Params, "level")
	if err != nil {
		return nil, err
	}

	pluginInstance.API.Log(ctx, level, msg)
	return "", nil
}

// handleGetTranslation adapts the GetTranslation wire call to the plugin API.
func (w *IPCHost) handleGetTranslation(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	key, err := requirePluginParam(request.Params, "key")
	if err != nil {
		return nil, err
	}
	result := pluginInstance.API.GetTranslation(ctx, key)
	return result, nil
}

// handleExecuteToolbarMsgAction adapts the ExecuteToolbarMsgAction wire call to the plugin API.
func (w *IPCHost) handleExecuteToolbarMsgAction(ctx context.Context, pluginInstance *plugin.Instance, request JsonRpcRequest) (any, error) {
	toolbarMsgId, err := requirePluginParam(request.Params, "toolbarMsgId")
	if err != nil {
		return nil, err
	}

	actionId, err := requirePluginParam(request.Params, "actionId")
	if err != nil {
		return nil, err
	}

	sessionId := util.GetContextSessionId(ctx)
	executeErr := plugin.GetPluginManager().ExecuteToolbarMsgAction(ctx, sessionId, toolbarMsgId, actionId)
	if executeErr != nil {
		return nil, executeErr
	}

	return "", nil
}
