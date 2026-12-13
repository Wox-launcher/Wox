package automationdriver

import (
	"context"
	"fmt"
	"strings"
	"time"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

type observedWindow struct {
	name  string
	state WindowState
}

// recordAction keeps the dispatched interaction even if its RPC times out. Polls and diagnostic reads leave it intact.
func (c *Client) recordAction(method string, params any) {
	description := method
	switch method {
	case "semantics.perform":
		action := params.(map[string]any)
		id := action["automationId"].(string)
		description = fmt.Sprintf("%s %s %q", method, action["action"], id)
		// Result action IDs include a generated UUID; the menu label identifies Copy versus Paste.
		if snapshot := c.lastSnapshot.Load(); snapshot != nil && action["action"] == woxui.AccessibilityActionActivate {
			if node, ok := Find(*snapshot, id); ok && node.Role == woxui.AccessibilityRoleMenuItem {
				description += fmt.Sprintf(" (%q)", node.Label)
			}
		}
	case "input.key", "input.key_event":
		key := params.(map[string]any)
		description = fmt.Sprintf("%s %v modifiers=%v", method, key["key"], key["modifiers"])
		if down, ok := key["down"]; ok {
			description += fmt.Sprintf(" down=%v", down)
		}
	case "window.focus_instance":
		description += " " + params.(map[string]string)["instanceName"]
	case "input.pointer", "input.text", "suite.reset", "window.show", "window.hide", "window.set_bounds",
		"window.open_settings", "window.open_selection_query", "window.open_file_selection_query", "window.open_quickjump_query", "window.upsert_query_hotkey", "window.trigger_query_hotkey",
		"render.invalidate", "render.metrics.reset", "render.repaint_debug", "render.caret_blink",
		"render.simulate_device_removed", "perf.install_fixture":
	default:
		return
	}
	c.lastAction.Store(description)
}

// FailureDiagnostics probes the UI before teardown. Each read has a fresh budget because the case may have expired.
func (c *Client) FailureDiagnostics() (string, *woxwidget.AutomationSnapshot) {
	action, _ := c.lastAction.Load().(string)
	if action == "" {
		action = "none"
	}
	var detail strings.Builder
	fmt.Fprintf(&detail, "last action=%s", action)
	// Keep the last frame the test actually observed if the UI no longer answers.
	snapshot := c.lastSnapshot.Load()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	current, err := c.Snapshot(ctx)
	cancel()
	if err != nil {
		fmt.Fprintf(&detail, "; current semantics unavailable: %v", err)
	} else if current.FrameID != 0 || snapshot == nil {
		snapshot = &current
	}
	if snapshot != nil {
		fmt.Fprintf(&detail, "; last semantics frame=%d generation=%d windowFocused=%t",
			snapshot.FrameID, snapshot.Tree.Generation, snapshot.Tree.WindowFocused)
	}
	name := "primary"
	observed := c.lastWindow.Load()
	if observed != nil {
		name = observed.name
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	state, err := c.WindowState(ctx, name)
	cancel()
	if err == nil {
		fmt.Fprintf(&detail, "; window %q=%+v", name, state)
	} else {
		fmt.Fprintf(&detail, "; window %q unavailable: %v", name, err)
		if observed != nil {
			fmt.Fprintf(&detail, " (last observed %+v)", observed.state)
		}
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	metrics, err := c.FrameMetrics(ctx)
	cancel()
	switch {
	case err != nil:
		fmt.Fprintf(&detail, "; last render frame unavailable: %v", err)
	case len(metrics.Recent) == 0:
		detail.WriteString("; no recorded render frame")
	default:
		frame := metrics.Recent[len(metrics.Recent)-1]
		fmt.Fprintf(&detail, "; last render frame=%d hostCompleted=%t presented=%t dropped=%t coalesced=%t backpressured=%t",
			frame.FrameID, frame.HostCompleted, frame.Presented, frame.Dropped, frame.Coalesced, frame.Backpressured)
	}
	return detail.String(), snapshot
}
