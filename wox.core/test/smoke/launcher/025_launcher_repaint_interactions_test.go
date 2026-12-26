//go:build wox_ui_smoke

package query

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"wox/test/automationdriver"
	"wox/test/smoke"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Test025LauncherRepaintInteractions checks every frame, including resize and buffer-repair frames.
// Flow: type/filter/pause/clear in the action panel, with and without repaint highlights.
// Evidence: action damage stays inside the panel and blur halo, including restored result rows.
func Test025LauncherRepaintInteractions(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows retained-buffer repaint contract")
	}
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		smoke.ShowLauncher(t, ctx, client)
		// A live Shell grid repaints independently of filtering. Keep a static
		// preview behind the panel so every damaged frame belongs to this interaction.
		smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "wox-smoke preview-scope ")
		snapshot := smoke.OpenResultActionPanel(t, ctx, client)
		if len(actionPanelResultNodes(snapshot)) == 0 {
			t.Fatal("expected result actions before filtering")
		}
		// Clear any desktop or prior-case pointer inside the window so shrinking the
		// action panel cannot trigger unrelated hover transitions under a stray cursor.
		if err := client.LeavePointer(ctx); err != nil {
			t.Fatal(err)
		}
		var panel woxui.Rect
		for _, node := range snapshot.Tree.Nodes {
			if strings.HasPrefix(node.AutomationID, "action-") {
				panel = unionRect(panel, node.Bounds)
			}
		}
		panel = expandRect(panel, 96)
		for _, mode := range []woxwidget.RepaintDebugMode{woxwidget.RepaintDebugOff, woxwidget.RepaintDebugRainbow} {
			if err := client.SetRepaintDebugMode(ctx, mode); err != nil {
				t.Fatal(err)
			}
			// Windows carries setup damage into the next back buffer even after a
			// quiet interval. Let the focused editor blink until a local repaint
			// confirms that the first filter will no longer repair the setup frame.
			if err := client.ResetFrameMetrics(ctx); err != nil {
				t.Fatal(err)
			}
			if err := waitForInteractionFrames(ctx, client, interactionSettleBudget, &panel); err != nil {
				t.Fatal(err)
			}
			for cycle := 0; cycle < 2; cycle++ {
				assertInteractionDamage(t, ctx, client, panel, "filter", func() error { return client.EnterText(ctx, "__missing__") })
				assertInteractionDamage(t, ctx, client, panel, "continued typing", func() error { return client.EnterText(ctx, "x") })
				filtered, err := client.Snapshot(ctx)
				if err != nil {
					t.Fatal(err)
				}
				input, found := automationdriver.Find(filtered, "action-search")
				if !found || input.Value != "__missing__x" || len(actionPanelResultNodes(filtered)) != 0 {
					t.Fatal("filter did not produce the expected empty panel")
				}
				assertInteractionDamage(t, ctx, client, panel, "clear after buffer history settles", func() error {
					if err := client.PressKey(ctx, woxui.Key("a"), woxui.KeyModifierControl); err != nil {
						return err
					}
					return client.PressKey(ctx, woxui.KeyBackspace, 0)
				})
				cleared, err := client.Snapshot(ctx)
				if err != nil {
					t.Fatal(err)
				}
				input, found = automationdriver.Find(cleared, "action-search")
				if !found || input.Value != "" || len(actionPanelResultNodes(cleared)) != len(actionPanelResultNodes(snapshot)) {
					t.Fatal("clearing did not restore the action rows")
				}
			}
		}
		if err := client.PressKey(ctx, woxui.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
		if err := client.SetRepaintDebugMode(ctx, woxwidget.RepaintDebugOff); err != nil {
			t.Fatal(err)
		}
	})
}

// interactionFrameQuiet is how long completed frames must stop arriving before the
// stream is settled. The next present carries retained-buffer repair, so this stays
// wider than a vsync, and it stays under the 500ms caret blink so a focused editor
// can still go quiet.
const interactionFrameQuiet = 200 * time.Millisecond

const (
	interactionSettleBudget  = 2 * time.Second
	interactionObserveBudget = 900 * time.Millisecond
)

// assertInteractionDamage checks every frame the action presents, starting from a settled stream.
func assertInteractionDamage(t *testing.T, ctx context.Context, client *automationdriver.Client, allowed woxui.Rect, label string, action func() error) {
	t.Helper()
	if err := client.ResetFrameMetrics(ctx); err != nil {
		t.Fatal(err)
	}
	if err := action(); err != nil {
		t.Fatal(err)
	}
	if err := waitForInteractionFrames(ctx, client, interactionObserveBudget, nil); err != nil {
		t.Fatal(err)
	}
	metrics, err := client.FrameMetrics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, frame := range metrics.Recent {
		if !frame.HostCompleted {
			continue
		}
		damage := frame.LogicalDamage
		// Empty completions cannot establish the bounds of an interaction.
		if damage.Width <= 0 || damage.Height <= 0 {
			continue
		}
		checked++
		if !containsRect(allowed, damage) {
			t.Fatalf("%s frame %d damage=%+v allowed=%+v", label, frame.FrameID, damage, allowed)
		}
	}
	if checked == 0 {
		snapshot, snapshotErr := client.Snapshot(ctx)
		input, found := automationdriver.Find(snapshot, "action-search")
		t.Fatalf("%s produced no observed frames: metrics=%+v input=%+v found=%t snapshotError=%v", label, metrics, input, found, snapshotErr)
	}
}

// During setup the latest presented frame must be local. After an action the
// caller checks every damaged frame, including any outside the panel.
func waitForInteractionFrames(ctx context.Context, client *automationdriver.Client, budget time.Duration, setupPanel *woxui.Rect) error {
	deadline := time.Now().Add(budget)
	var quietSince time.Time
	var lastID uint64
	var damage woxui.Rect
	for {
		metrics, err := client.FrameMetrics(ctx)
		if err != nil {
			return err
		}
		now := time.Now()
		for _, frame := range metrics.Recent {
			if !frame.HostCompleted || !frame.Presented || frame.FrameID <= lastID {
				continue
			}
			lastID = frame.FrameID
			damage = frame.LogicalDamage
			quietSince = now
		}
		ready := damage.Width > 0 && damage.Height > 0 && (setupPanel == nil || containsRect(*setupPanel, damage))
		if ready && now.Sub(quietSince) >= interactionFrameQuiet {
			return nil
		}
		if !now.Before(deadline) {
			if setupPanel != nil {
				return fmt.Errorf("action panel did not settle: frame %d damage=%+v allowed=%+v", lastID, damage, *setupPanel)
			}
			return nil
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
