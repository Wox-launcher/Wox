package launcher

import (
	"sync"
	"testing"
	"time"
)

// testUIRunner models the synchronous serialization provided by woxui.Call.
type testUIRunner struct {
	mu sync.Mutex
}

func (r *testUIRunner) Run(_ string, fn func()) error {
	r.Do(fn)
	return nil
}

func (r *testUIRunner) Do(fn func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn()
}

// Wait for two requests without assuming which worker runs first.
func waitSettingsPreloads[T any](t *testing.T, events <-chan T) [2]T {
	t.Helper()
	var results [2]T
	for i := range results {
		select {
		case results[i] = <-events:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for settings catalogs")
		}
	}
	return results
}
