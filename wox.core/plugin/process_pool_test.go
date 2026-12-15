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

func TestProcessPoolPreflightStartSurvivesStandbyReclaim(t *testing.T) {
	ctx := t.Context()
	var starts atomic.Int32
	entered, proceed := make(chan struct{}), make(chan struct{})
	pool := NewProcessPool(func() Host {
		// NewProcessPool calls factory once for the prototype Host before any Start().
		if starts.Add(1) == 2 {
			return &cancellableStartHost{entered: entered, proceed: proceed}
		}
		return &standbyTestHost{pid: int(starts.Load())}
	})
	pool.standbyEnabled = func() bool { return true }
	t.Cleanup(func() { pool.Stop(context.Background()) })

	// 1. Standby reclamation with no enabled plugins must not cancel an in-flight preflight Start.
	startDone := make(chan error, 1)
	go func() { startDone <- pool.Start(ctx) }()
	<-entered

	lifecycle := &pluginLifecycle{}
	lifecycle.maintainStandby(ctx, pool, true, time.Now())
	close(proceed)
	require.NoError(t, <-startDone)
	require.Zero(t, pool.ProcessID())
	pool.mu.Lock()
	require.True(t, pool.reclaimed)
	require.NotNil(t, pool.lastAttempt)
	require.Nil(t, pool.standby)
	pool.mu.Unlock()

	// 2. Subsequent preflight Start while reclaimed still probes the runtime without retaining standby.
	require.NoError(t, pool.Start(ctx))
	require.Equal(t, int32(3), starts.Load())
	require.Zero(t, pool.ProcessID())

	// 3. Background standby warm is still canceled by standby reclamation.
	bgEntered, bgProceed := make(chan struct{}), make(chan struct{})
	bgPool := NewProcessPool(func() Host {
		return &cancellableStartHost{entered: bgEntered, proceed: bgProceed}
	})
	bgPool.standbyEnabled = func() bool { return true }
	t.Cleanup(func() { bgPool.Stop(context.Background()) })

	warmDone := make(chan error, 1)
	go func() { warmDone <- bgPool.warm(ctx, 0, false) }()
	<-bgEntered

	lifecycle.maintainStandby(ctx, bgPool, true, time.Now())
	require.ErrorIs(t, <-warmDone, context.Canceled)
}
