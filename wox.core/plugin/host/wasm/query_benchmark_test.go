package wasm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
	"wox/plugin"

	"github.com/stretchr/testify/require"
)

// BenchmarkWasmTyping measures the final edit to its first nonempty guest batch.
// Intermediate edits use separate contexts and are superseded at a 20 ms cadence.
func BenchmarkWasmTyping(b *testing.B) {
	for _, scenario := range []struct {
		name                       string
		queue, slowPrefix, indexed bool
	}{
		{name: "warm"},
		{name: "warm-indexed", indexed: true},
		{name: "queued", queue: true},
		{name: "executing", slowPrefix: true},
		{name: "executing-indexed", slowPrefix: true, indexed: true},
	} {
		b.Run(scenario.name, func(b *testing.B) {
			_, wp, instance := loadFixturePlugin(b, 1024, nil)
			wantRows := "0"
			if scenario.indexed {
				// Configure the fixture before the timed bursts, including all future recovery Init calls.
				require.NoError(b, wp.InitWithError(b.Context(), plugin.InitParams{
					BackgroundAllowed: true, API: instance.API, PluginDirectory: instance.PluginDirectory,
				}))
				wantRows = "50000"
			}
			check, err := wp.QueryWithError(b.Context(), plugin.Query{Search: "index-size"})
			require.NoError(b, err)
			require.Len(b, check.Results, 1)
			require.Equal(b, wantRows, check.Results[0].Title)

			var firstBatches, waits, inits []time.Duration
			var rebuilds, queuedCancellations int
			command := ""
			if scenario.slowPrefix {
				command = "slow-prefix"
			}
			for b.Loop() {
				if scenario.queue {
					wp.callGate <- struct{}{} // Another operation holds the module until the final edit.
				}
				type sample struct {
					timing   wasmQueryTiming
					elapsed  time.Duration
					response plugin.QueryResponse
					err      error
				}
				var edits [4]sample
				var finished [4]chan struct{}
				var cancel context.CancelFunc
				for i, prefix := range []string{"i", "it", "ite", "item"} {
					started := time.Now()
					if cancel != nil {
						cancel()
					}
					ctx, stop := context.WithCancel(b.Context())
					cancel = stop
					query := plugin.Query{SessionId: "typing", Id: fmt.Sprintf("%d-%d", len(firstBatches), i), Search: prefix, Command: command}
					finished[i] = make(chan struct{})
					go func() {
						defer close(finished[i])
						e := &edits[i]
						e.response, e.err = wp.queryWithTiming(ctx, query, &e.timing)
						e.elapsed = time.Since(started)
					}()
					if i < len(edits)-1 {
						time.Sleep(time.Until(started.Add(20 * time.Millisecond)))
					} else if scenario.queue {
						<-wp.callGate
					}
				}
				for _, done := range finished {
					<-done
				}
				cancel()
				for _, e := range edits {
					waits = append(waits, e.timing.queueWait)
					rebuilds += e.timing.rebuilds
					if e.timing.recoveryInit > 0 {
						inits = append(inits, e.timing.recoveryInit)
					}
					if e.err != nil {
						require.True(b, errors.Is(e.err, context.Canceled), "%v", e.err)
						if !e.timing.enteredGate {
							queuedCancellations++
						}
					}
				}
				last := edits[len(edits)-1]
				require.NoError(b, last.err)
				require.Len(b, last.response.Results, 1)
				require.Equal(b, "echo:item", last.response.Results[0].Title)
				firstBatches = append(firstBatches, last.elapsed)
			}
			reportP95 := func(label string, values []time.Duration) {
				if len(values) > 0 {
					slices.Sort(values)
					// Nearest-rank P95, including small runs where the maximum is the 95th percentile.
					rank := (95*len(values) + 99) / 100
					b.ReportMetric(float64(values[rank-1])/float64(time.Millisecond), label)
				}
			}
			reportP95("ms/first-batch-p95", firstBatches)
			reportP95("ms/gate-p95", waits)
			reportP95("ms/recovery-init-p95", inits)
			b.ReportMetric(float64(rebuilds)/float64(b.N), "rebuilds/burst")
			b.ReportMetric(float64(queuedCancellations)/float64(b.N), "queue-cancels/burst")
		})
	}
}
