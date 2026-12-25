//go:build wox_automation

package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"wox/internal/rpc"
	"wox/ui/automation"
)

type managementAutomationRequest struct {
	Method string
	Params json.RawMessage
}

// Parent process metrics and query commands stay local. Only surface operations follow the active management window.
func (a *App) ForwardAutomation(ctx context.Context, method string, params json.RawMessage) (any, bool, error) {
	_, p := a.managementPeer()
	if p == nil {
		return nil, false, nil
	}
	var result json.RawMessage
	err := p.Call(ctx, "automation", managementAutomationRequest{method, params}, &result)
	if method == "window.hide" && (err == nil || errors.Is(err, io.ErrClosedPipe)) {
		return true, true, a.management.process.WaitForExit(ctx, p)
	}
	if err != nil {
		select {
		case <-p.Done():
			return nil, false, nil
		default:
		}
	}
	return result, true, err
}

func (a *App) bindManagementAutomation(p *rpc.Peer) {
	rpc.Bind(p, "automation", func(ctx context.Context, r managementAutomationRequest) (any, error) {
		return automation.DispatchSurface(ctx, a, r.Method, r.Params)
	})
}
