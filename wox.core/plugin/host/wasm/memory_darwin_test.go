package wasm

import (
	"testing"
	"wox/plugin"

	"github.com/stretchr/testify/require"
)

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
	host.UnloadPlugin(t.Context(), instance.Metadata)
	require.Nil(t, wp.memory.data)
}
