package host

import (
	"context"
	"encoding/json"
	"wox/plugin"
)

// handleSettingPage binds the page factory to the interpreter that registered it.
func (w *IPCHost) handleSettingPage(ctx context.Context, i *plugin.Instance, r JsonRpcRequest) (any, error) {
	raw := []byte(r.Params["option"])
	if r.Method == "UpdateSettingPage" {
		var o plugin.UpdateSettingPageOption
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
		return i.API.UpdateSettingPage(ctx, o), nil
	}
	var o plugin.UnregisterSettingPageOption
	if err := json.Unmarshal(raw, &o); err != nil {
		return nil, err
	}
	if r.Method == "UnregisterSettingPage" {
		return i.API.UnregisterSettingPage(ctx, o), nil
	}
	option := plugin.RemoteSettingPage(o.Key, func(ctx context.Context, method string, payload any) (json.RawMessage, error) {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		result, err := w.invokeMethod(ctx, i.Metadata, method, map[string]string{"Page": string(data)})
		if err != nil || method != "openSettingPage" {
			return nil, err
		}
		var decoded json.RawMessage
		err = w.decodeHostResult(result, &decoded)
		return decoded, err
	})
	return i.API.RegisterSettingPage(ctx, option), nil
}
