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

func TestProcessPoolTogglesStandbyWithoutStoppingDedicatedHosts(t *testing.T) {
	ctx := t.Context()
	var enabled atomic.Bool
	var nextPID atomic.Int32
	enabled.Store(true)
	pool := NewProcessPool(func() Host {
		return &standbyTestHost{pid: int(nextPID.Add(1))}
	})
	pool.standbyEnabled = enabled.Load
	t.Cleanup(func() { pool.Stop(context.Background()) })
	dedicated := &dedicatedHost{ProcessPool: pool, id: "one"}
	t.Cleanup(func() { dedicated.Stop(context.Background()) })
	lifecycle := &pluginLifecycle{instances: []*Instance{{Host: dedicated}}}
	now := time.Now()
	lifecycle.maintainStandby(ctx, pool, true, now)
	initial := pool.ProcessID()
	require.Positive(t, initial)

	require.NoError(t, dedicated.Start(ctx))
	require.Equal(t, initial, dedicated.ProcessID())
	require.Eventually(t, func() bool { return pool.ProcessID() > 0 }, time.Second, time.Millisecond)
	require.NotEqual(t, pool.ProcessID(), dedicated.ProcessID())

	enabled.Store(false)
	lifecycle.maintainStandby(ctx, pool, false, now)
	require.Zero(t, pool.ProcessID())
	require.True(t, dedicated.IsStarted(ctx))
	// Install and refresh can still check the runtime without retaining an interpreter.
	beforeProbe := nextPID.Load()
	require.NoError(t, pool.Start(ctx))
	require.Equal(t, beforeProbe+1, nextPID.Load())
	require.Zero(t, pool.ProcessID())
	dedicated.Stop(ctx)
	require.NoError(t, dedicated.Start(ctx))
	require.True(t, dedicated.IsStarted(ctx))
	require.Zero(t, pool.ProcessID())

	enabled.Store(true)
	lifecycle.maintainStandby(ctx, pool, true, now)
	require.Positive(t, pool.ProcessID())
	lifecycle.maintainStandby(ctx, pool, false, now)
	lifecycle.maintainStandby(ctx, pool, false, now.Add(pluginIdleTimeoutDuration(ctx)))
	require.Zero(t, pool.ProcessID())
	require.True(t, dedicated.IsStarted(ctx))
	lifecycle.maintainStandby(ctx, pool, true, now.Add(pluginIdleTimeoutDuration(ctx)))
	require.Positive(t, pool.ProcessID())
}

func TestProcessPoolDiscardsInFlightStandbyWhenDisabled(t *testing.T) {
	ctx := t.Context()
	var enabled atomic.Bool
	enabled.Store(true)
	entered, proceed := make(chan struct{}), make(chan struct{})
	pool := NewProcessPool(func() Host {
		return &cancellableStartHost{entered: entered, proceed: proceed}
	})
	pool.standbyEnabled = enabled.Load
	done := make(chan error, 1)
	go func() { done <- pool.warm(ctx, 0, false) }()
	<-entered
	enabled.Store(false)
	close(proceed)
	require.NoError(t, <-done)
	require.Nil(t, pool.standby)
	require.False(t, pool.IsStarted(ctx))
}
