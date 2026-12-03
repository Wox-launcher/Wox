package host

import (
	"context"
	"encoding/json"
	"wox/plugin"
)

func (w *WebsocketHost) handleAcquireKeepAlive(ctx context.Context, i *plugin.Instance, r JsonRpcRequest) (any, error) {
	var opt plugin.AcquireKeepAliveOption
	if err := json.Unmarshal([]byte(r.Params["option"]), &opt); err != nil {
		return plugin.AcquireKeepAliveResult{ErrMsg: err.Error()}, nil
	}
	return i.API.AcquireKeepAlive(ctx, opt), nil
}

func (w *WebsocketHost) handleReleaseKeepAlive(ctx context.Context, i *plugin.Instance, r JsonRpcRequest) (any, error) {
	var opt plugin.ReleaseKeepAliveOption
	if err := json.Unmarshal([]byte(r.Params["option"]), &opt); err != nil {
		return plugin.ReleaseKeepAliveResult{ErrMsg: err.Error()}, nil
	}
	return i.API.ReleaseKeepAlive(ctx, opt), nil
}
