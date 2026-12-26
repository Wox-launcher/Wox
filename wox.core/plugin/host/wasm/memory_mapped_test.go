//go:build darwin || linux || windows

package wasm

import (
	"testing"

	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/require"
	"github.com/tetratelabs/wazero"
)

// A zero-page minimum can grow later, but a zero maximum must stay empty.
func TestGuestMemoryEmpty(t *testing.T) {
	const page = 65536
	var mem guestMemory
	defer mem.release()
	empty := mem.Allocate(0, 0)
	require.Empty(t, empty.Reallocate(0))
	require.Nil(t, empty.Reallocate(page))
	mem.release()

	buf := mem.Allocate(0, 2*page)
	require.True(t, mem.mapped)
	require.Zero(t, cap(buf.Reallocate(0)))
	first := buf.Reallocate(page)
	require.Len(t, first, page)
	first[page-1] = 42
	require.Nil(t, buf.Reallocate(3*page))
	grown := buf.Reallocate(2 * page)
	require.Equal(t, byte(42), grown[page-1])
	require.Zero(t, grown[page])
}

// Growth must preserve live bytes and expose zeroes, even across repeated guest loads.
func TestGuestMemoryGrowthAndRelease(t *testing.T) {
	const page = 65536
	var mem guestMemory
	defer mem.release()
	for range 2 {
		buf := mem.Allocate(page, 4*page)
		require.True(t, mem.mapped)
		first := buf.Reallocate(page)
		require.Equal(t, page, cap(first))
		require.Zero(t, first[0])
		first[0] = 42
		grown := buf.Reallocate(4 * page)
		require.Same(t, &first[0], &grown[0])
		require.Equal(t, byte(42), grown[0])
		require.Zero(t, grown[page])
		require.Nil(t, buf.Reallocate(4*page+1))
		buf.Free()
		require.True(t, mem.mapped)
		require.Equal(t, byte(42), grown[0])
		mem.release()
		require.Nil(t, mem.data)
		require.False(t, mem.mapped)
		mem.release()
	}
}

// A trap retires the old mapping even if wazero already closed the module.
// Recovery must attach a fresh mapping and unload must release it again.
func TestGuestMemoryFollowsModuleLifetime(t *testing.T) {
	host, wp, instance := loadFixturePlugin(t, 128, nil)
	require.True(t, wp.memory.mapped)
	_, err := wp.QueryWithError(t.Context(), plugin.Query{Id: "trap", SessionId: "s", Search: "oom"})
	require.Error(t, err)
	require.Nil(t, wp.memory.data)
	_, err = wp.QueryWithError(t.Context(), plugin.Query{Id: "next", SessionId: "s", Search: "hello"})
	require.NoError(t, err)
	require.True(t, wp.memory.mapped)
	host.UnloadPlugin(t.Context(), plugin.Metadata{Id: instance.Metadata.Id})
	require.Nil(t, wp.memory.data)
}

// ABI validation happens after memory allocation but before the host owns a live module.
func TestGuestMemoryReleasedOnInvalidABI(t *testing.T) {
	ctx := t.Context()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(4))
	defer rt.Close(ctx)
	compiled, err := rt.CompileModule(ctx, buildMinimalWasm(2, false))
	require.NoError(t, err)
	wp := &WasmPlugin{runtime: rt, compiled: compiled, selectionPaths: util.NewHashMap[string, []string]()}
	require.ErrorContains(t, wp.instantiateGuestLocked(ctx), "unsupported wox ABI")
	require.Nil(t, wp.memory.data)
	require.False(t, wp.memory.mapped)
}
