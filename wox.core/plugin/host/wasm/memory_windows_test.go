package wasm

import (
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// Check the actual reservation, including pages the guest hasn't requested.
func TestGuestMemoryWindowsCommit(t *testing.T) {
	const page = 65536
	const memFree = 0x10000 // MEM_FREE is missing from x/sys/windows.
	var mem guestMemory
	defer mem.release()
	buf := mem.Allocate(page, 4*page)
	require.True(t, mem.mapped)
	base := uintptr(unsafe.Pointer(unsafe.SliceData(buf.Reallocate(page))))
	state := func(offset uintptr) uint32 {
		t.Helper()
		var info windows.MemoryBasicInformation
		require.NoError(t, windows.VirtualQuery(base+offset, &info, unsafe.Sizeof(info)))
		return info.State
	}
	require.EqualValues(t, windows.MEM_COMMIT, state(0))
	require.EqualValues(t, windows.MEM_RESERVE, state(page))
	require.Len(t, buf.Reallocate(3*page), 3*page)
	require.EqualValues(t, windows.MEM_COMMIT, state(2*page))
	require.EqualValues(t, windows.MEM_RESERVE, state(3*page))
	mem.release()
	require.EqualValues(t, memFree, state(0))
}
