package wasm

import (
	"unsafe"

	"github.com/tetratelabs/wazero/experimental"
	"golang.org/x/sys/windows"
)

// Reserve the address range without charging the system commit limit for
// every guest's maximum. Length tracks committed bytes, capacity the reservation.
func (m *guestMemory) Allocate(initial, limit uint64) experimental.LinearMemory {
	if limit == 0 {
		return m
	}
	base, err := windows.VirtualAlloc(0, uintptr(limit), windows.MEM_RESERVE, windows.PAGE_NOACCESS)
	if err == nil {
		// VirtualAlloc returns a non-Go address that stays valid until VirtualFree.
		m.data = unsafe.Slice((*byte)(unsafe.Pointer(base)), limit)[:0]
		m.mapped = true
		if m.Reallocate(initial) != nil {
			return m
		}
		m.release()
	}
	// Wazero requires the minimum to succeed. Under address or commit pressure
	// keep a fixed minimum buffer and reject growth rather than move shared memory.
	m.data = make([]byte, initial)
	return m
}

// WASM grows in 64 KiB pages. Commit just the new suffix before exposing
// it, keeping the previous length and contents intact if the commit fails.
func (m *guestMemory) Reallocate(size uint64) []byte {
	if size > uint64(cap(m.data)) {
		return nil
	}
	if size > uint64(len(m.data)) {
		start := uintptr(unsafe.Pointer(unsafe.SliceData(m.data))) + uintptr(len(m.data))
		if _, err := windows.VirtualAlloc(start, uintptr(size)-uintptr(len(m.data)), windows.MEM_COMMIT, windows.PAGE_READWRITE); err != nil {
			return nil
		}
		m.data = m.data[:size]
	}
	return m.data[:size:size]
}

func unmapGuestMemory(data []byte) {
	_ = windows.VirtualFree(uintptr(unsafe.Pointer(unsafe.SliceData(data))), 0, windows.MEM_RELEASE)
}
