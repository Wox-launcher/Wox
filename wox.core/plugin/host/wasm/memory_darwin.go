package wasm

import (
	"context"

	"github.com/tetratelabs/wazero/experimental"
	"golang.org/x/sys/unix"
)

// Each guest gets its own zero-filled address range. Only touched pages cost
// physical memory, and memory.grow never copies the old heap into a Go slice.
type guestMemory struct {
	data   []byte
	mapped bool
}

// Allocate reserves the module's validated maximum, capped by the host.
// Wazero requires the initial allocation to succeed and shared memory to stay put.
func (m *guestMemory) Allocate(_ uint64, limit uint64) experimental.LinearMemory {
	if limit == 0 {
		return m
	}
	data, err := unix.Mmap(-1, 0, int(limit), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON)
	if err != nil {
		m.data = make([]byte, limit)
		return m
	}
	m.data, m.mapped = data, true
	return m
}

func (m *guestMemory) Reallocate(size uint64) []byte {
	if size > uint64(len(m.data)) {
		return nil
	}
	return m.data[:size:size]
}

// Cancellation can close a module while a nested host call is returning to
// guest code. Only the owner of callGate may unmap the generation's memory.
func (*guestMemory) Free() {}

func (m *guestMemory) release() {
	if m.mapped {
		_ = unix.Munmap(m.data)
	}
	*m = guestMemory{}
}

func (m *guestMemory) withAllocator(ctx context.Context) context.Context {
	return experimental.WithMemoryAllocator(ctx, m)
}
