//go:build !darwin && !linux && !windows

package wasm

import "context"

type guestMemory struct{}

func (*guestMemory) withAllocator(ctx context.Context) context.Context { return ctx }
func (*guestMemory) release()                                          {}
