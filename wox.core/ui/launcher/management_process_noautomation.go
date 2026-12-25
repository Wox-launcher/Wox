//go:build !wox_automation

package launcher

import "wox/internal/rpc"

func (a *App) bindManagementAutomation(*rpc.Peer) {}
