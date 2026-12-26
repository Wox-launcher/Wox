//go:build darwin || linux

package wasm

import (
	"github.com/tetratelabs/wazero/experimental"
	"golang.org/x/sys/unix"
)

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

// Reallocate exposes only the logical size, leaving the rest demand-paged.
func (m *guestMemory) Reallocate(size uint64) []byte {
	if size > uint64(len(m.data)) {
		return nil
	}
	return m.data[:size:size]
}

func unmapGuestMemory(data []byte) {
	_ = unix.Munmap(data)
}
