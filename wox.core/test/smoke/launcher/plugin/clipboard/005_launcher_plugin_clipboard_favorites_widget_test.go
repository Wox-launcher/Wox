//go:build wox_ui_smoke

package clipboard

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
	"wox/common"
	"wox/test/automationdriver"
	"wox/test/smoke"
	ui "wox/ui/runtime"
	"wox/ui/widget"

	"github.com/stretchr/testify/require"
)

// Test005LauncherPluginClipboardFavoritesWidget favorites a real history entry and copies it from the homepage.
func Test005LauncherPluginClipboardFavoritesWidget(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, c *automationdriver.Client) {
		smoke.PreserveClipboard(t)
		smoke.ShowLauncher(t, ctx, c)
		marker := fmt.Sprintf("wox-widget-%d", time.Now().UnixNano())
		require.NoError(t, writeExternalClipboard(marker))
		waitForClipboardResult(t, ctx, c, marker)
		smoke.SelectLauncherResultLabelPrefix(t, ctx, c, marker)
		waitNode := func(prefix, label string) ui.AccessibilityNode {
			t.Helper()
			var node ui.AccessibilityNode
			_, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
				for _, n := range s.Tree.Nodes {
					if strings.HasPrefix(n.AutomationID, prefix) && n.Enabled && (label == "" || n.Label == label) {
						node = n
						return true
					}
				}
				return false
			})
			require.NoError(t, err, prefix)
			return node
		}
		activateNode := func(prefix, label string) {
			t.Helper()
			require.NoError(t, c.Perform(ctx, waitNode(prefix, label).AutomationID, ui.AccessibilityActionActivate, ""))
		}
		activateExact := func(id string) {
			t.Helper()
			_, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
				n, ok := automationdriver.Find(s, id)
				return ok && n.Enabled
			})
			require.NoError(t, err, id)
			require.NoError(t, c.Perform(ctx, id, ui.AccessibilityActionActivate, ""))
		}
		favoriteAction := func(key string) {
			t.Helper()
			label := smoke.LocalizedText(t, ctx, c, key)
			smoke.OpenResultActionPanel(t, ctx, c)
			activateNode("action-result-", label)
			smoke.WaitForResultActionsClosed(t, ctx, c)
		}
		favoriteAction("plugin_clipboard_mark_favorite")
		require.NoError(t, writeExternalClipboard(marker+"-ordinary-history"))
		smoke.ReplaceLauncherQuery(t, ctx, c, "")
		smoke.OpenWidgetManager(t, ctx, c)
		activateExact("widget-settings-add-" + common.ClipboardPluginID + "-favorites")
		_, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			_, found := automationdriver.Find(s, "widget-settings-remove")
			return found
		})
		require.NoError(t, err)
		require.NoError(t, c.Hide(ctx))
		smoke.ShowLauncher(t, ctx, c)
		row := waitNode("widget-item-", marker)
		pos := ui.Point{X: row.Bounds.X + row.Bounds.Width - 2, Y: row.Bounds.Y + row.Bounds.Height/2}
		require.NoError(t, c.MovePointer(ctx, pos))
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, ok := automationdriver.Find(s, row.AutomationID)
			return ok && n.Hovered
		})
		require.NoError(t, err)
		smoke.WaitForClipboardText(t, ctx, marker+"-ordinary-history")
		copied := smoke.LocalizedText(t, ctx, c, "toolbar_copied")
		clickRow := func() {
			t.Helper()
			require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos}))
			require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos}))
		}
		// Single click selects the item without copying; a second click completes the double click and copies.
		clickRow()
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			n, ok := automationdriver.Find(s, row.AutomationID)
			return ok && n.Selected
		})
		require.NoError(t, err)
		smoke.WaitForClipboardText(t, ctx, marker+"-ordinary-history")
		clickRow()
		clickRow()
		smoke.WaitForClipboardText(t, ctx, marker)
		_, err = c.WaitForWindowState(ctx, "overlay.wox_notifier", func(state automationdriver.WindowState) bool { return state.Visible })
		require.NoError(t, err)
		require.NoError(t, c.FocusInstance(ctx, "overlay.wox_notifier"))
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			message, ok := automationdriver.Find(s, "text-overlay-message-wox_notifier")
			return ok && message.Value == copied
		})
		require.NoError(t, err)
		require.NoError(t, c.FocusInstance(ctx, "primary"))
		s, err := c.Snapshot(ctx)
		require.NoError(t, err)
		for _, n := range s.Tree.Nodes {
			if strings.HasPrefix(n.AutomationID, "widget-item-") {
				require.NotEqual(t, marker+"-ordinary-history", n.Label)
			}
		}
		smoke.OpenWidgetManager(t, ctx, c)
		activateExact("widget-settings-remove")
		require.NoError(t, c.Hide(ctx))
		smoke.ShowLauncher(t, ctx, c)
		smoke.SetLauncherQueryAndWaitComplete(t, ctx, c, "cb fav "+marker)
		smoke.SelectLauncherResultLabelPrefix(t, ctx, c, marker)
		favoriteAction("plugin_clipboard_cancel_favorite")
	})
}
