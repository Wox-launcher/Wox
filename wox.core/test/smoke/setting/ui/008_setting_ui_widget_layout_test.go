//go:build wox_ui_smoke

package ui

import (
	"context"
	"github.com/stretchr/testify/require"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wox/common"
	"wox/test/automationdriver"
	"wox/test/smoke"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Exercise editing with duplicate instances and the mixed-template layout on the live homepage.
func Test008SettingUIWidgetLayout(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, c *automationdriver.Client) {
		click := func(id string) {
			t.Helper()
			if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool { n, ok := automationdriver.Find(s, id); return ok && n.Enabled }); err != nil {
				t.Fatalf("wait for %s: %v", id, err)
			}
			if err := c.Perform(ctx, id, ui.AccessibilityActionActivate, ""); err != nil {
				t.Fatal(err)
			}
		}
		memoryCard := "widget-settings-add-" + common.GlancePluginID + "-memory/card"
		node := func(id string) ui.AccessibilityNode {
			t.Helper()
			s, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool { _, ok := automationdriver.Find(s, id); return ok })
			require.NoError(t, err, id)
			n, _ := automationdriver.Find(s, id)
			return n
		}
		require.NoError(t, c.OpenSettings(ctx, "/general/widgets"))
		node("widget-settings-back")
		require.NoError(t, c.Hide(ctx))
		require.NoError(t, c.OpenSettings(ctx, ""))
		node("settings.page.general")
		click("widget-settings-manage")
		node("widget-settings-back")
		click("settings-nav-general")
		click("widget-settings-manage")
		point := func(n ui.AccessibilityNode, x float32) ui.Point {
			return ui.Point{X: n.Bounds.X + n.Bounds.Width*x, Y: n.Bounds.Y + n.Bounds.Height/2}
		}
		drag := func(from, to ui.Point, release bool) {
			t.Helper()
			require.NoError(t, c.MovePointer(ctx, from))
			require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: from}))
			require.NoError(t, c.MovePointer(ctx, to))
			if release {
				require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: to}))
			}
		}
		waitPreview := func(count int) []ui.AccessibilityNode {
			t.Helper()
			var rows []ui.AccessibilityNode
			_, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
				rows = nil
				for _, n := range s.Tree.Nodes {
					if strings.HasPrefix(n.AutomationID, "preview-widget-card-") {
						if !strings.Contains(n.Value, "%") {
							return false
						}
						rows = append(rows, n)
					}
				}
				return len(rows) == count
			})
			require.NoError(t, err, "live Settings preview")
			return rows
		}
		row := node("widget-layout-preview")
		// Filter the library so Memory stays pinned to the top row and remains in the viewport after widget-instance-settings expands.
		require.NoError(t, c.Perform(ctx, "widget-library-search", ui.AccessibilityActionSetValue, "Memory"))
		_, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			searchNode, ok := automationdriver.Find(s, "widget-library-search")
			if !ok || searchNode.Value != "Memory" {
				return false
			}
			mgr, ok := automationdriver.Find(s, "widget-manager")
			if !ok {
				return false
			}
			card, ok := automationdriver.Find(s, memoryCard)
			return ok && card.Bounds.Y >= mgr.Bounds.Y && card.Bounds.Y+card.Bounds.Height <= mgr.Bounds.Y+mgr.Bounds.Height
		})
		require.NoError(t, err, "filter widget library to Memory")
		drag(point(node(memoryCard), .5), point(row, .5), true)
		first := waitPreview(1)[0].AutomationID
		drag(point(node(memoryCard), .5), point(node(first), .2), true)
		ids := waitPreview(2)
		second := ids[0].AutomationID
		if second == first {
			second = ids[1].AutomationID
		}
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			one, _ := automationdriver.Find(s, first)
			two, _ := automationdriver.Find(s, second)
			return two.Bounds.X < one.Bounds.X && one.Bounds.Width == two.Bounds.Width
		})
		require.NoError(t, err, "insertion before target")
		handle := node("widget-divider-" + strings.TrimPrefix(second, "preview-widget-card-"))
		from := point(handle, .5)
		to := ui.Point{X: from.X + row.Bounds.Width*.18, Y: from.Y}
		drag(from, to, false)
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, _ := automationdriver.Find(s, handle.AutomationID)
			_, oldWidthOptions := automationdriver.Find(s, "widget-width-options")
			return n.Value == "67%" && !oldWidthOptions
		})
		require.NoError(t, err, "draft width must be visible before release without changing the saved width")
		require.NoError(t, c.PressKey(ctx, ui.KeyEscape, 0))
		require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: to}))
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, _ := automationdriver.Find(s, handle.AutomationID)
			return n.Value == "50%"
		})
		require.NoError(t, err, "Escape restores the saved divider")
		drag(from, to, true)
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, _ := automationdriver.Find(s, handle.AutomationID)
			return n.Value == "67%"
		})
		require.NoError(t, err, "snap divider to eight columns")
		drag(point(node(second), .3), point(node(first), .85), true)
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			one, _ := automationdriver.Find(s, first)
			two, _ := automationdriver.Find(s, second)
			return one.Bounds.X == row.Bounds.X && two.Bounds.X > one.Bounds.X
		})
		require.NoError(t, err, "reorder by dragging")
		out := point(node(memoryCard), .5)
		drag(point(node(second), .5), out, false)
		require.NoError(t, c.PressKey(ctx, ui.KeyEscape, 0))
		require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: out}))
		require.Len(t, waitPreview(2), 2)
		drag(point(node(second), .5), out, true)
		waitPreview(1)
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, _ := automationdriver.Find(s, first)
			_, handle := automationdriver.FindByAutomationIDPrefix(s, "widget-divider-")
			return !handle && math.Abs(float64(n.Bounds.Width-row.Bounds.Width)) < 1
		})
		require.NoError(t, err, "last card reclaims full width")
		require.NoError(t, c.Perform(ctx, "widget-library-search", ui.AccessibilityActionSetValue, ""))
		click("widget-settings-add-" + common.MediaPlayerPluginID + "-now-playing")
		click("widget-settings-left")
		click("widget-settings-add-" + common.ConverterPluginID + "-world-clock")
		// Set up 50/25/25. The second divider must still work when its two neighbors are at minimum width.
		pair, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			handles := 0
			for _, n := range s.Tree.Nodes {
				if strings.HasPrefix(n.AutomationID, "widget-divider-") {
					handles++
				}
			}
			return handles == 2
		})
		require.NoError(t, err)
		leftHandle, _ := automationdriver.FindByAutomationIDPrefix(pair, "widget-divider-")
		rightID := "widget-divider-" + strings.TrimPrefix(first, "preview-widget-card-")
		require.NotEqual(t, rightID, leftHandle.AutomationID)
		from = point(leftHandle, .5)
		drag(from, ui.Point{X: from.X + row.Bounds.Width*.17, Y: from.Y}, true)
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			left, _ := automationdriver.Find(s, leftHandle.AutomationID)
			right, _ := automationdriver.Find(s, rightID)
			memory, _ := automationdriver.Find(s, first)
			media, _ := automationdriver.Find(s, "preview-widget-card-"+strings.TrimPrefix(leftHandle.AutomationID, "widget-divider-"))
			near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 0.5 }
			return left.Value == "50%" && right.Value == "75%" && media.Value != "" &&
				near(media.Bounds.X, row.Bounds.X) && near(media.Bounds.X+media.Bounds.Width, left.Bounds.X) &&
				near(memory.Bounds.X, left.Bounds.X+left.Bounds.Width) && near(memory.Bounds.X+memory.Bounds.Width, right.Bounds.X)
		})
		require.NoError(t, err)
		require.Equal(t, smoke.LocalizedText(t, ctx, c, "ui_widget_settings"), node("widget-instance-settings").Label)
		if dir := os.Getenv("WOX_SMOKE_ARTIFACT_DIR"); dir != "" {
			smoke.WaitForPresentation(t, ctx, c)
			require.NoError(t, c.Capture(ctx, filepath.Join(dir, "homepage-widget-dividers.png")))
		}
		from = point(node(rightID), .5)
		drag(from, ui.Point{X: from.X - row.Bounds.Width*.085, Y: from.Y}, true)
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			left, _ := automationdriver.Find(s, leftHandle.AutomationID)
			right, _ := automationdriver.Find(s, rightID)
			return left.Value == "42%" && right.Value == "67%"
		})
		require.NoError(t, err, "right divider borrows one column beyond a minimum-width neighbor")
		if err := c.Hide(ctx); err != nil {
			t.Fatal(err)
		}
		smoke.ShowLauncher(t, ctx, c)
		cards := func(s widget.AutomationSnapshot) []ui.AccessibilityNode {
			var rows []ui.AccessibilityNode
			for _, n := range s.Tree.Nodes {
				if strings.HasPrefix(n.AutomationID, "widget-card-") && n.Role == ui.AccessibilityRoleButton {
					rows = append(rows, n)
				}
			}
			return rows
		}
		snap, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			rows := cards(s)
			return len(rows) == 3 && rows[0].Value != "" && strings.Contains(rows[1].Value, "%") && strings.Contains(rows[2].Value, ":")
		})
		if err != nil {
			t.Fatal(err)
		}
		smoke.AssertNoDiagnostics(t, snap)
		if dir := os.Getenv("WOX_SMOKE_ARTIFACT_DIR"); dir != "" {
			smoke.WaitForPresentation(t, ctx, c)
			require.NoError(t, c.Capture(ctx, filepath.Join(dir, "homepage-compact-widgets.png")))
		}
		for _, key := range []ui.Key{ui.KeyArrowUp, ui.KeyArrowRight} {
			if err := c.PressKey(ctx, key, 0); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool { rows := cards(s); return len(rows) == 3 && rows[1].Selected }); err != nil {
			t.Fatal(err)
		}
		snap = smoke.SetLauncherQueryAndWaitComplete(t, ctx, c, "wox-smoke group-jump ")
		if len(cards(snap)) != 0 {
			t.Fatal("widgets remained visible in query results")
		}
		if err := c.OpenSettings(ctx, "/general"); err != nil {
			t.Fatal(err)
		}
		click("widget-settings-manage")
		const search = "widget-library-search"
		require.NoError(t, c.Perform(ctx, search, ui.AccessibilityActionFocus, ""))
		require.NoError(t, c.EnterText(ctx, "ab"))
		require.NoError(t, c.PressKey(ctx, ui.KeyBackspace, 0))
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, ok := automationdriver.Find(s, search)
			return ok && n.Value == "a"
		})
		require.NoError(t, err, "Backspace edits the widget search")

		at := point(node(first), .5)
		for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
			require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: at}))
		}
		// The selector installs its Backspace handler on the selected frame.
		selector := "widget-select-" + strings.TrimPrefix(first, "preview-widget-card-")
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, ok := automationdriver.Find(s, selector)
			return ok && n.Focused && n.Selected
		})
		require.NoError(t, err, "click focuses and selects the card")
		require.NoError(t, c.PressKey(ctx, ui.KeyBackspace, 0))
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			_, present := automationdriver.Find(s, first)
			return !present
		})
		require.NoError(t, err, "Backspace removes the clicked card")
		for range 2 {
			click("widget-settings-remove")
		}
	})
}
