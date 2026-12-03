package plugin

import (
	"context"
	"strings"
	"testing"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPICacheReadWriteDeleteAndIsolation(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)
	t.Setenv("USERPROFILE", tempHome)
	loc := util.GetLocation()
	require.NoError(t, loc.Init())

	ctx := context.Background()
	apiA := NewAPI(&Instance{Metadata: Metadata{Id: "cache-plugin-a"}})
	apiB := NewAPI(&Instance{Metadata: Metadata{Id: "cache-plugin-b"}})

	// Missing entry returns Success=true, Found=false.
	miss := apiA.ReadCache(ctx, ReadCacheOption{Key: "watchlist_quotes"})
	assert.True(t, miss.Success)
	assert.False(t, miss.Found)
	assert.Empty(t, miss.Data)

	// Write, read, and overwrite.
	wr := apiA.WriteCache(ctx, WriteCacheOption{Key: "watchlist_quotes", Data: `{"AAPL":210}`})
	assert.True(t, wr.Success, wr.ErrMsg)
	rd := apiA.ReadCache(ctx, ReadCacheOption{Key: "watchlist_quotes"})
	assert.True(t, rd.Success)
	assert.True(t, rd.Found)
	assert.Equal(t, `{"AAPL":210}`, rd.Data)

	wr2 := apiA.WriteCache(ctx, WriteCacheOption{Key: "watchlist_quotes", Data: `{"AAPL":215}`})
	assert.True(t, wr2.Success)
	rd2 := apiA.ReadCache(ctx, ReadCacheOption{Key: "watchlist_quotes"})
	assert.True(t, rd2.Found)
	assert.Equal(t, `{"AAPL":215}`, rd2.Data)

	// Isolated per plugin ID.
	other := apiB.ReadCache(ctx, ReadCacheOption{Key: "watchlist_quotes"})
	assert.True(t, other.Success)
	assert.False(t, other.Found)

	// Delete removes entry and is idempotent.
	del := apiA.DeleteCache(ctx, DeleteCacheOption{Key: "watchlist_quotes"})
	assert.True(t, del.Success)
	delAgain := apiA.DeleteCache(ctx, DeleteCacheOption{Key: "watchlist_quotes"})
	assert.True(t, delAgain.Success)
	afterDel := apiA.ReadCache(ctx, ReadCacheOption{Key: "watchlist_quotes"})
	assert.True(t, afterDel.Success)
	assert.False(t, afterDel.Found)
}

func TestAPICacheRejectsInvalidKeysAndOversizedPayloads(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)
	t.Setenv("USERPROFILE", tempHome)
	loc := util.GetLocation()
	require.NoError(t, loc.Init())

	ctx := context.Background()
	api := NewAPI(&Instance{Metadata: Metadata{Id: "cache-plugin-validation"}})

	for _, badKey := range []string{"", ".", "..", "../secret", "a/b", `a\b`, "key with spaces", strings.Repeat("a", maxCacheKeyLength+1)} {
		r := api.ReadCache(ctx, ReadCacheOption{Key: badKey})
		assert.False(t, r.Success, "ReadCache should reject key %q", badKey)
		w := api.WriteCache(ctx, WriteCacheOption{Key: badKey, Data: "x"})
		assert.False(t, w.Success, "WriteCache should reject key %q", badKey)
		d := api.DeleteCache(ctx, DeleteCacheOption{Key: badKey})
		assert.False(t, d.Success, "DeleteCache should reject key %q", badKey)
	}

	oversized := strings.Repeat("x", maxCacheEntryBytes+1)
	w := api.WriteCache(ctx, WriteCacheOption{Key: "too_big", Data: oversized})
	assert.False(t, w.Success)
	assert.Contains(t, w.ErrMsg, "exceeds")
}
