package setting

import (
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

// The window includes today and six previous local dates, independent of DST.
func TestQueryShortcutUsage(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	now := time.Date(2026, 3, 10, 0, 30, 0, 0, zone)
	key := QueryEntrance{"clipboard", "fav"}
	var rows []QueryHotkeyUsage
	record := func(offset int, direct bool) bool {
		var changed bool
		rows, changed = updateQueryUsage(rows, key, now.AddDate(0, 0, offset), direct, false)
		return changed
	}
	require.True(t, record(-6, true))
	require.True(t, record(-1, false))
	require.True(t, record(0, false))
	require.False(t, record(0, false))
	count, _ := rows[0].Eligible(now)
	require.Zero(t, count)
	require.True(t, record(0, true))
	require.False(t, record(0, false))
	count, latest := rows[0].Eligible(now)
	require.Equal(t, 3, count)
	require.Equal(t, now.Format(time.DateOnly), latest)
	count, _ = rows[0].Eligible(now.AddDate(0, 0, 1))
	require.Zero(t, count)
	rows, _ = updateQueryUsage(rows, key, now, false, true)
	require.False(t, record(10, true))
	require.True(t, rows[0].Dismissed)
	require.Empty(t, rows[0].Days)
}
