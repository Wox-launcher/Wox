package wasm

import (
	"context"
	"encoding/json"
	"wox/plugin"
)

// Bind the factory to this WASM generation so late opens cannot wake a replacement.
func handleRegisterSettingPage(p *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params struct{ Key string }
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	return api.RegisterSettingPage(ctx, plugin.RemoteSettingPage(params.Key, p.bindSubscription())), nil
}

// Revoke future opens and close active documents for this key.
func handleUnregisterSettingPage(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params plugin.UnregisterSettingPageOption
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	return api.UnregisterSettingPage(ctx, params), nil
}

// Wait for the renderer to accept the sequence before returning to the guest.
func handleUpdateSettingPage(_ *WasmPlugin, ctx context.Context, api plugin.API, raw json.RawMessage) (any, error) {
	var params plugin.UpdateSettingPageOption
	if err := unmarshalParams(raw, &params); err != nil {
		return nil, err
	}
	return api.UpdateSettingPage(ctx, params), nil
}
