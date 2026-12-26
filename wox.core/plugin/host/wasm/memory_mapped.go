//go:build darwin || linux || windows

package wasm

import (
	"context"

	"github.com/tetratelabs/wazero/experimental"
)

// Each guest gets its own zero-filled address range. Only touched pages cost
// physical memory, and memory.grow never copies the old heap into a Go slice.
type guestMemory struct {
	data   []byte
	mapped bool
}

// Cancellation can close a module while a nested host call is returning to
// guest code. Only the owner of callGate may unmap the generation's memory.
func (*guestMemory) Free() {}

// release also handles partial initialization and repeated teardown.
func (m *guestMemory) release() {
	if m.mapped {
		unmapGuestMemory(m.data)
	}
	*m = guestMemory{}
}

func (m *guestMemory) withAllocator(ctx context.Context) context.Context {
	return experimental.WithMemoryAllocator(ctx, m)
}
