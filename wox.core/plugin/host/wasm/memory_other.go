//go:build !darwin

package wasm

import "context"

type guestMemory struct{}

func (*guestMemory) withAllocator(ctx context.Context) context.Context { return ctx }
func (*guestMemory) release()                                          {}
