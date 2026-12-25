package scheduler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNextSkipsMissedSlotsWithoutDrifting(t *testing.T) {
	slot := time.Unix(100, 0)
	period := 30 * time.Second
	require.Equal(t, slot, Next(slot, period, slot.Add(-time.Second)))
	require.Equal(t, slot.Add(period), Next(slot, period, slot))
	require.Equal(t, slot.Add(5*period), Next(slot, period, slot.Add(4*period+time.Second)))
	require.Equal(t, slot.Add(period), Next(time.Time{}, period, slot))
	require.Zero(t, Next(slot, 0, slot))
}

func TestPlanIntersectsOnlyCompatibleWindows(t *testing.T) {
	now := time.Unix(100, 0)
	home := Window{now, now.Add(5 * time.Second)}
	desk := Window{now.Add(2 * time.Second), now.Add(4 * time.Second)}
	fixed := Window{now.Add(3 * time.Second), now.Add(3 * time.Second)}
	later := Window{now.Add(6 * time.Second), now.Add(6 * time.Second)}
	require.Equal(t, fixed, Plan("a", []Window{home, later, desk, fixed}, later.Due))
	batch := Plan("a", []Window{home, later, desk}, time.Time{})
	require.Equal(t, desk.Latest, batch.Latest)
	require.False(t, batch.Due.Before(desk.Due))
	require.False(t, batch.Due.After(desk.Latest))
	require.Equal(t, batch, Plan("a", []Window{desk, home, later}, time.Time{}))
	require.Equal(t, desk.Latest, Plan("a", []Window{desk, home, later}, later.Due).Due)
	require.Zero(t, Plan("a", nil, now))
}

// The same phase must survive the handler advancing its clock before the
// snapshots are claimed, as well as another full cycle of network latency.
func TestAlignmentAcrossPeriods(t *testing.T) {
	at := time.Now()
	for _, tc := range []struct {
		name                         string
		anchor, period, offset, want int
	}{
		{"same", 60, 60, -17, 0},
		{"long handler interval", 300, 60, -138, -120},
		{"long widget interval", 60, 300, 43, 60},
		{"unaligned periods", 60, 43, -17, -17},
		{"bounded correction", 60, 60, 1, 31},
		{"half interval", 60, 10, 1, 6},
		{"long period cap", 600, 600, -100, -70},
		{"disabled", 0, 60, -20, -20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := Cadence{at, time.Duration(tc.anchor) * time.Second}
			period := time.Duration(tc.period) * time.Second
			due := at.Round(0).Add(time.Duration(tc.offset) * time.Second)
			got := clock.Align(due, period)
			require.True(t, got.Equal(at.Add(time.Duration(tc.want)*time.Second)))
			require.False(t, got.Before(due))
			clock.Slot = clock.Slot.Add(clock.Period)
			require.Equal(t, got, clock.Align(due, period))
		})
	}
}

func TestAlignmentConvergesWithoutDrift(t *testing.T) {
	anchor := time.Now()
	due := anchor.Round(0).Add(time.Second)
	for n := range 10 {
		clock := Cadence{anchor, time.Minute}
		aligned := clock.Align(due, time.Minute)
		if n >= 1 {
			require.Equal(t, anchor.Add(time.Minute), aligned)
		}
		due = Next(aligned, time.Minute, aligned.Add(2*time.Second))
		anchor = anchor.Add(time.Minute)
	}
}
