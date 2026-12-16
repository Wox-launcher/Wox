//go:build !linux && !darwin && !windows

package supervisor

import "context"

func (*Manager) StartStackCapture(context.Context) {}

func (m *Manager) watchUI(context.Context, int) func() { return func() {} }

func (*Manager) StartUIHeartbeat(context.Context, func(func()) error) {}

func (*Manager) requestChildStackSnapshot(int) bool { return false }

func (*Manager) listPidStackDumps(int) map[string]struct{} { return nil }
