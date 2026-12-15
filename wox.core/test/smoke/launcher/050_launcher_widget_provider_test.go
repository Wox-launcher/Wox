//go:build wox_ui_smoke

package query

import (
	"context"
	"strings"
	"testing"

	"wox/test/automationdriver"
	"wox/test/smoke"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Test050LauncherWidgetProvider exercises the plugin manifest, both host
// calls and the refreshed card after a successful action in a real launcher.
func Test050LauncherWidgetProvider(t *testing.T) {
	const source = `# {
#   "Id": "com.wox.smoke.widget",
#   "Name": "Widget provider smoke",
#   "Version": "1.0.0",
#   "MinWoxVersion": "2.4.2",
#   "Runtime": "PYTHON",
#   "TriggerKeywords": ["widgetsmoke"],
#   "SupportedOS": ["Windows", "Linux", "Macos"],
#   "Widgets": [{
#     "Id": "status", "Name": "Service status", "Template": "status", "RefreshIntervalSeconds": 3600,
#     "SettingDefinitions": [{"Type": "textbox", "Value": {"Key": "service", "Label": "Service", "DefaultValue": "Build"}}]
#   }, {
#     "Id": "meters", "Name": "Meters", "Template": "stats", "RefreshIntervalSeconds": 3600
#   }]
# }
from wox_plugin import AcquireKeepAliveOption, ReleaseKeepAliveOption, QueryResponse, Result, WoxImage
import json

class WidgetPlugin:
    async def init(self, ctx, params):
        self.api = params.api
        self.lease_id = ""

    async def query(self, ctx, query):
        title = "Widget provider ready"
        if query.search.strip() == "calls":
            raw = await self.api.get_setting(ctx, "meterCalls") or "{}"
            counts = json.loads(raw)
            summary = ", ".join(f"{k}={counts[k]}" for k in sorted(counts))
            title = "Meter requests: " + summary
        return QueryResponse(results=[Result(title=title, icon=WoxImage.new_emoji("🧪"))])

    async def get_widget_snapshots(self, ctx, option):
        state = "running" if self.lease_id else "idle"
        action = {"Id": "stop", "Title": "Stop build"} if self.lease_id else {"Id": "start", "Title": "Start build"}
        snapshots = []
        for item in option["Instances"]:
            if item["WidgetId"] == "meters":
                reason = option.get("Reason") or "unknown"
                counts = json.loads(await self.api.get_setting(ctx, "meterCalls") or "{}")
                counts[reason] = counts.get(reason, 0) + 1
                await self.api.save_setting(ctx, "meterCalls", json.dumps(counts), False)
                snapshots.append({"InstanceId": item["InstanceId"],
                                  "Title": f"Meters r={counts.get('resize', 0)}",
                                  "Stats": [{"Value": f"Meter {n}"} for n in range(1, 6)]})
            else:
                snapshots.append({"InstanceId": item["InstanceId"],
                                  "Status": {"Title": item["Settings"]["service"] + " " + state},
                                  "Actions": [action]})
        return {"Snapshots": snapshots}

    async def run_widget_action(self, ctx, option):
        if option["WidgetId"] == "status":
            if option["ActionId"] == "start" and not self.lease_id:
                lease = await self.api.acquire_keep_alive(ctx, AcquireKeepAliveOption(reason="Build in progress"))
                self.lease_id = lease.lease_id
                return {"Success": lease.success}
            if option["ActionId"] == "stop" and self.lease_id:
                await self.api.release_keep_alive(ctx, ReleaseKeepAliveOption(lease_id=self.lease_id))
                self.lease_id = ""
                return {"Success": True}
        return {"Success": False}

plugin = WidgetPlugin()
`
	writeQueryRequirementPlugin(t, "Wox.Plugin.SmokeWidget.py", source)
	smoke.Case(t, func(ctx context.Context, c *automationdriver.Client) {
		smoke.ShowLauncher(t, ctx, c)
		waitForQueryRequirementResult(t, ctx, c, "widgetsmoke ", "Widget provider ready")
		smoke.ReplaceLauncherQuery(t, ctx, c, "")
		if err := c.OpenSettings(ctx, "/general"); err != nil {
			t.Fatal(err)
		}
		activate := func(id string) {
			t.Helper()
			if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
				n, ok := automationdriver.Find(s, id)
				return ok && n.Enabled
			}); err != nil {
				t.Fatalf("wait for %s: %v", id, err)
			}
			if err := c.Perform(ctx, id, ui.AccessibilityActionActivate, ""); err != nil {
				t.Fatalf("activate %s: %v", id, err)
			}
		}
		activate("widget-settings-manage")
		activate("widget-settings-add-com.wox.smoke.widget-status")
		activate("widget-settings-add-com.wox.smoke.widget-meters")
		var previewID string
		_, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			for _, n := range s.Tree.Nodes {
				if strings.HasPrefix(n.AutomationID, "preview-widget-card-") && n.Value == "Meter 1, Meter 2" {
					previewID = n.AutomationID
					return true
				}
			}
			return false
		})
		if err != nil {
			t.Fatal(err)
		}
		scroll := func(id string, phase ui.ScrollPhase, deltas ...float32) {
			t.Helper()
			n, err := c.MovePointerTo(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			at := ui.Point{X: n.Bounds.X + n.Bounds.Width/2, Y: n.Bounds.Y + n.Bounds.Height/2}
			for _, dy := range deltas {
				if err := c.Pointer(ctx, ui.PointerEvent{Kind: ui.PointerScroll, Position: at, Scroll: ui.Point{Y: dy}, ScrollPhase: phase}); err != nil {
					t.Fatal(err)
				}
			}
		}
		scroll(previewID, ui.ScrollPhaseUnspecified, -40)
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, _ := automationdriver.Find(s, previewID)
			return n.Value == "Meter 3, Meter 4"
		}); err != nil {
			t.Fatal(err)
		}
		activate("widget-page-" + strings.TrimPrefix(previewID, "preview-widget-card-") + "-3")
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, _ := automationdriver.Find(s, previewID)
			return n.Value == "Meter 5"
		}); err != nil {
			t.Fatal(err)
		}
		if err := c.Hide(ctx); err != nil {
			t.Fatal(err)
		}
		smoke.ShowLauncher(t, ctx, c)
		waitCard := func(value string) string {
			t.Helper()
			var id string
			snap, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
				for _, n := range s.Tree.Nodes {
					if strings.HasPrefix(n.AutomationID, "widget-card-") && strings.TrimSpace(n.Value) == value {
						id = n.AutomationID
						return true
					}
				}
				return false
			})
			if err != nil {
				t.Fatalf("wait for card %q: %v", value, err)
			}
			smoke.AssertNoDiagnostics(t, snap)
			return id
		}
		id := waitCard("Build idle")
		target, err := c.MovePointerTo(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		actionPrefix := strings.Replace(id, "widget-card-", "widget-", 1) + "-action-"
		start := actionPrefix + "start"
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			card, _ := automationdriver.Find(s, id)
			_, hasDefault := automationdriver.Find(s, "toolbar-action-"+start)
			return card.Hovered && !card.Selected && !hasDefault
		}); err != nil {
			t.Fatalf("hover must highlight the card without selecting it: %v", err)
		}
		center := ui.Point{X: target.Bounds.X + target.Bounds.Width/2, Y: target.Bounds.Y + target.Bounds.Height/2}
		for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
			if err := c.Pointer(ctx, ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: center}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			card, _ := automationdriver.Find(s, id)
			_, hasDefault := automationdriver.Find(s, "toolbar-action-"+start)
			_, staleResult := automationdriver.FindByAutomationIDPrefix(s, "toolbar-action-result-")
			return card.Selected && hasDefault && !staleResult
		}); err != nil {
			t.Fatalf("clicked card did not take ownership of the footer: %v", err)
		}
		activate("result-toolbar-more")
		activate("action-" + start)
		if next := waitCard("Build running"); id != next {
			t.Fatalf("card identity changed from %s to %s", id, next)
		}
		activate("toolbar-action-" + actionPrefix + "stop")
		waitCard("Build idle")
		meters := waitCard("Meter 1, Meter 2")
		if _, err := c.MovePointerTo(ctx, meters); err != nil {
			t.Fatal(err)
		}
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			old, _ := automationdriver.Find(s, id)
			next, _ := automationdriver.Find(s, meters)
			_, primary := automationdriver.Find(s, "toolbar-action-"+start)
			return old.Selected && !old.Hovered && next.Hovered && !next.Selected && primary
		}); err != nil {
			t.Fatalf("hovering a sibling must preserve the selected card's actions: %v", err)
		}
		scroll(meters, ui.ScrollPhaseBegan, -80)
		scroll(meters, ui.ScrollPhaseMomentum, -40, -20)
		waitCard("Meter 3, Meter 4")
		scroll(meters, ui.ScrollPhaseBegan, -40)
		waitCard("Meter 5")
		scroll(meters, ui.ScrollPhaseBegan, 40)
		scroll(meters, ui.ScrollPhaseMomentum, 40, 20)
		waitCard("Meter 3, Meter 4")
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			old, _ := automationdriver.Find(s, id)
			_, primary := automationdriver.Find(s, "toolbar-action-"+start)
			return old.Selected && primary
		}); err != nil {
			t.Fatalf("scroll paging stole keyboard selection: %v", err)
		}
		if err := c.PressKey(ctx, ui.KeyArrowRight, 0); err != nil {
			t.Fatal(err)
		}
		refresh := strings.Replace(meters, "widget-card-", "widget-", 1) + "-refresh"
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			_, ok := automationdriver.Find(s, "toolbar-action-"+refresh)
			return ok
		}); err != nil {
			t.Fatalf("keyboard-selected card did not expose refresh: %v", err)
		}
		panel := smoke.OpenResultActionPanel(t, ctx, c)
		if _, ok := automationdriver.Find(panel, "action-"+refresh); !ok {
			t.Fatal("Actions shortcut did not open the selected card's panel")
		}
		for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
			if err := c.Pointer(ctx, ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: center}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			card, _ := automationdriver.Find(s, id)
			_, open := automationdriver.Find(s, "action-search")
			return card.Selected && !open
		}); err != nil {
			t.Fatalf("clicking another card must dismiss the previous card's actions and select it: %v", err)
		}
		if err := c.Hide(ctx); err != nil {
			t.Fatal(err)
		}
		smoke.ShowLauncher(t, ctx, c)
		waitCard("Meter 3, Meter 4")
		dot := "widget-page-" + strings.TrimPrefix(meters, "widget-card-") + "-3"
		n, err := c.MovePointerTo(ctx, dot)
		if err != nil {
			t.Fatal(err)
		}
		pos := ui.Point{X: n.Bounds.X + n.Bounds.Width/2, Y: n.Bounds.Y + n.Bounds.Height/2}
		for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
			if err := c.Pointer(ctx, ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: pos}); err != nil {
				t.Fatal(err)
			}
		}
		waitCard("Meter 5")
		mod := ui.KeyModifierControl
		if ui.KeyModifierMeta.HasPrimary() {
			mod = ui.KeyModifierMeta
		}
		if err := c.PressKey(ctx, ui.KeyArrowUp, mod|ui.KeyModifierShift); err != nil {
			t.Fatal(err)
		}
		waitCard("Meter 3, Meter 4")
		activate("result-toolbar-more")
		meterActions := "action-" + strings.Replace(meters, "widget-card-", "widget-", 1) + "-"
		activate(meterActions + "shrink")
		// Wait for each async resize snapshot before the next resize or removal so
		// removing the card cannot cancel a queued second resize refresh.
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			card, _ := automationdriver.Find(s, meters)
			return card.Selected && card.Bounds.Width < target.Bounds.Width && card.Label == "Meters r=1"
		}); err != nil {
			t.Fatalf("shrinking the selected card must reduce its displayed width: %v", err)
		}
		if err := c.PressKey(ctx, ui.Key("="), mod); err != nil {
			t.Fatal(err)
		}
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			card, _ := automationdriver.Find(s, meters)
			return card.Selected && card.Bounds.Width == target.Bounds.Width && card.Label == "Meters r=2"
		}); err != nil {
			t.Fatalf("growing the card must restore its width: %v", err)
		}
		activate(meterActions + "move-left")
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			first, _ := automationdriver.Find(s, meters)
			second, _ := automationdriver.Find(s, id)
			_, right := automationdriver.Find(s, meterActions+"move-right")
			return first.Selected && first.Bounds.X < second.Bounds.X && right
		}); err != nil {
			t.Fatalf("moving an instance must preserve its selection: %v", err)
		}
		activate(meterActions + "remove")
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			_, gone := automationdriver.Find(s, meters)
			_, panel := automationdriver.Find(s, "action-search")
			remaining, kept := automationdriver.Find(s, id)
			return !gone && !panel && kept && remaining.Bounds.Width >= target.Bounds.Width*2
		}); err != nil {
			t.Fatalf("removing the selected widget must dismiss its panel and expand the remaining card: %v", err)
		}
		waitForQueryRequirementResult(t, ctx, c, "widgetsmoke calls", "Meter requests: interval=1, manual=2, resize=2")
		if err := c.OpenSettings(ctx, "/general"); err != nil {
			t.Fatal(err)
		}
		snap, err := c.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := automationdriver.Find(snap, "widget-settings-remove"); !ok {
			activate("widget-settings-manage")
		}
		activate("widget-settings-remove")
	})
}
