package plugin

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type standbyTestHost struct {
	fakeHost
	pid     int
	running atomic.Bool
}

func (h *standbyTestHost) Start(context.Context) error {
	h.running.Store(true)
	return nil
}

func (h *standbyTestHost) Stop(context.Context)           { h.running.Store(false) }
func (h *standbyTestHost) IsStarted(context.Context) bool { return h.running.Load() }

func (h *standbyTestHost) ProcessID() int {
	if h.running.Load() {
		return h.pid
	}
	return 0
}

func TestProcessPoolResizesWithoutStoppingDedicatedHosts(t *testing.T) {
	ctx := t.Context()
	var count, nextPID atomic.Int32
	count.Store(3)
	pool := NewProcessPoolWithStandbyLimit(func() Host {
		return &standbyTestHost{pid: int(nextPID.Add(1))}
	}, func(context.Context) int { return int(count.Load()) })
	t.Cleanup(func() { pool.Stop(context.Background()) })
	dedicated := &dedicatedHost{ProcessPool: pool, id: "one"}
	t.Cleanup(func() { dedicated.Stop(context.Background()) })
	lifecycle := &pluginLifecycle{instances: []*Instance{{Host: dedicated}}}
	now := time.Now()
	lifecycle.maintainStandby(ctx, pool, true, now)
	initial := pool.StandbyPIDs()
	require.Len(t, initial, 3)

	require.NoError(t, dedicated.Start(ctx))
	require.Contains(t, initial, dedicated.ProcessID())
	require.Eventually(t, func() bool { return len(pool.StandbyPIDs()) == 3 }, time.Second, time.Millisecond)
	require.NotContains(t, pool.StandbyPIDs(), dedicated.ProcessID())

	count.Store(1)
	lifecycle.maintainStandby(ctx, pool, false, now)
	require.Len(t, pool.StandbyPIDs(), 1)
	require.True(t, dedicated.IsStarted(ctx))

	count.Store(0)
	lifecycle.maintainStandby(ctx, pool, true, now)
	require.Empty(t, pool.StandbyPIDs())
	require.True(t, dedicated.IsStarted(ctx))
	// Install and refresh can still check the runtime without retaining an interpreter.
	beforeProbe := nextPID.Load()
	require.NoError(t, pool.Start(ctx))
	require.Equal(t, beforeProbe+1, nextPID.Load())
	require.Empty(t, pool.StandbyPIDs())
	dedicated.Stop(ctx)
	require.NoError(t, dedicated.Start(ctx))
	require.True(t, dedicated.IsStarted(ctx))
	require.Empty(t, pool.StandbyPIDs())

	count.Store(2)
	lifecycle.maintainStandby(ctx, pool, true, now)
	require.Len(t, pool.StandbyPIDs(), 2)
	lifecycle.maintainStandby(ctx, pool, false, now)
	lifecycle.maintainStandby(ctx, pool, false, now.Add(pluginIdleTimeoutDuration(ctx)))
	require.Empty(t, pool.StandbyPIDs())
	require.True(t, dedicated.IsStarted(ctx))
	lifecycle.maintainStandby(ctx, pool, true, now.Add(pluginIdleTimeoutDuration(ctx)))
	require.Len(t, pool.StandbyPIDs(), 2)
}

func TestProcessPoolDiscardsInFlightStandbyAfterLimitDrops(t *testing.T) {
	ctx := t.Context()
	var count atomic.Int32
	count.Store(1)
	entered, proceed := make(chan struct{}), make(chan struct{})
	pool := NewProcessPoolWithStandbyLimit(func() Host {
		return &cancellableStartHost{entered: entered, proceed: proceed}
	}, func(context.Context) int { return int(count.Load()) })
	done := make(chan error, 1)
	go func() { done <- pool.warm(ctx, 0, false) }()
	<-entered
	count.Store(0)
	close(proceed)
	require.NoError(t, <-done)
	require.Empty(t, pool.standby)
	require.False(t, pool.IsStarted(ctx))
}
