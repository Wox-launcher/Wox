//go:build wox_ui_smoke

package perf

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"wox/test/smoke"
	"wox/test/smokeperf"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestPhaseBudgetsRejectSingleOutlier keeps strict runs subject to the original ceiling.
func TestPhaseBudgetsRejectSingleOutlier(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "false")
	t.Setenv("WOX_PERF_LOW_CPU", "0")
	samples := make([]woxui.FrameMetricsSample, perfSampleCount-perfWarmupSamples)
	budget := frameBudgetFor(smokeperf.ScenarioHover, "darwin")
	if err := checkPhaseBudgets(smokeperf.ScenarioHover, "darwin", samples); err != nil {
		t.Fatal(err)
	}
	samples[len(samples)-1].AccessibilityMicroseconds = budget.a11y + 1
	if err := checkPhaseBudgets(smokeperf.ScenarioHover, "darwin", samples); err == nil {
		t.Fatal("one slow frame must still exceed the strict budget")
	}
	t.Setenv("WOX_PERF_LOW_CPU", "1")
	samples[len(samples)-1].AccessibilityMicroseconds = 2 * budget.a11y
	if err := checkPhaseBudgets(smokeperf.ScenarioHover, "darwin", samples); err != nil {
		t.Fatalf("low CPU budget should accept its exact ceiling: %v", err)
	}
	samples[len(samples)-1].AccessibilityMicroseconds++
	if err := checkPhaseBudgets(smokeperf.ScenarioHover, "darwin", samples); err == nil {
		t.Fatal("low CPU budget must reject a frame above twice the local ceiling")
	}
	t.Setenv("GITHUB_ACTIONS", "true")
	if err := checkPhaseBudgets(smokeperf.ScenarioPluginCatalog, "darwin", samples); err != nil {
		t.Fatalf("the catalog has its own phase ceiling: %v", err)
	}
	if err := checkPhaseBudgets(smokeperf.ScenarioHover, "darwin", samples); err != nil {
		t.Fatalf("CI budget should tolerate a small local overrun: %v", err)
	}
	samples[len(samples)-1].AccessibilityMicroseconds = 5*budget.a11y + 1
	if err := checkPhaseBudgets(smokeperf.ScenarioHover, "darwin", samples); err == nil {
		t.Fatal("CI must still reject a frame beyond its expanded ceiling")
	}
}

// TestSnapshotQuietIgnoresRedraws waits through content changes but not repeated identical frames.
func TestSnapshotQuietIgnoresRedraws(t *testing.T) {
	var calls, lastChange atomic.Int64
	client := smoke.StubAutomationClient(t, func(w http.ResponseWriter, r *http.Request) {
		count := calls.Add(1)
		if count <= 8 {
			lastChange.Store(time.Now().UnixNano())
		}
		snapshot := woxwidget.AutomationSnapshot{Tree: woxui.AccessibilityTree{
			Generation: uint64(count),
			Nodes:      []woxui.AccessibilityNode{{AutomationID: "chat.messages", Label: fmt.Sprint(min(count, 8))}},
		}}
		if err := json.NewEncoder(w).Encode(map[string]any{"result": snapshot}); err != nil {
			t.Errorf("encode snapshot: %v", err)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	const quiet = 100 * time.Millisecond
	waitForSnapshotQuiet(t, ctx, client, quiet)
	if calls.Load() <= 8 || time.Since(time.Unix(0, lastChange.Load())) < quiet {
		t.Fatal("quiet wait returned before the final content settled")
	}
}
