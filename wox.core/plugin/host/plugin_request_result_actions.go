package host

import (
	"context"
	"encoding/json"

	"wox/plugin"
	"wox/util"
)

// handleRegisterResultAction retains a callback token. Payloads cross the socket only on invocation.
func (w *WebsocketHost) handleRegisterResultAction(ctx context.Context, owner *plugin.Instance, req JsonRpcRequest) (any, error) {
	var wire struct {
		Action     plugin.ResultActionDescriptor
		CallbackId string
	}
	if err := json.Unmarshal([]byte(req.Params["option"]), &wire); err != nil {
		return plugin.RegisterResultActionResult{ErrMsg: err.Error()}, nil
	}
	if wire.CallbackId == "" {
		return plugin.RegisterResultActionResult{ErrMsg: "missing callback id"}, nil
	}
	meta := plugin.Metadata{Id: owner.Metadata.Id, Name: owner.Metadata.Name, I18n: owner.Metadata.I18n}
	invoke := func(c context.Context, method string, subject any) {
		raw, err := json.Marshal(subject)
		if err == nil {
			_, err = w.invokeMethod(c, meta, method, map[string]string{"CallbackId": wire.CallbackId, "ActionContext": string(raw)})
		}
		if err != nil {
			util.GetLogger().Error(c, "result action callback failed: "+err.Error())
		}
	}
	option := plugin.RegisterResultActionOption{Action: wire.Action}
	if wire.Action.Type == plugin.QueryResultActionTypeForm {
		option.OnSubmit = func(c context.Context, subject plugin.ResultFormActionContext) {
			invoke(c, "onSubmitResultActionForm", subject)
		}
	} else {
		option.Handler = func(c context.Context, subject plugin.ResultActionContext) {
			invoke(c, "onExecuteResultAction", subject)
		}
	}
	return owner.API.RegisterResultAction(ctx, option), nil
}

func (w *WebsocketHost) handleUnregisterResultAction(ctx context.Context, owner *plugin.Instance, req JsonRpcRequest) (any, error) {
	var option plugin.UnregisterResultActionOption
	if err := json.Unmarshal([]byte(req.Params["option"]), &option); err != nil {
		return plugin.UnregisterResultActionResult{ErrMsg: err.Error()}, nil
	}
	return owner.API.UnregisterResultAction(ctx, option), nil
}
