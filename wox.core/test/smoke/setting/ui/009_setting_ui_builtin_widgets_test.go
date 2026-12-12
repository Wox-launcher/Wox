//go:build wox_ui_smoke

package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wox/common"
	"wox/test/automationdriver"
	"wox/test/smoke"
	ui "wox/ui/runtime"
	"wox/ui/widget"

	"github.com/stretchr/testify/require"
)

// Test009SettingUIBuiltinWidgets exercises registration, instance options and cached content in a native window.
func Test009SettingUIBuiltinWidgets(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, c *automationdriver.Client) {
		activate := func(id string) {
			t.Helper()
			_, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
				n, ok := automationdriver.Find(s, id)
				return ok && n.Enabled
			})
			require.NoError(t, err, id)
			require.NoError(t, c.Perform(ctx, id, ui.AccessibilityActionActivate, ""), id)
		}
		configure := func(key, value string) {
			t.Helper()
			var id string
			_, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
				for _, n := range s.Tree.Nodes {
					if strings.HasPrefix(n.AutomationID, "setting-text-widget-config-") && strings.HasSuffix(n.AutomationID, "-"+key) {
						id = n.AutomationID
						return true
					}
				}
				return false
			})
			require.NoError(t, err)
			field, err := c.MovePointerTo(ctx, id)
			require.NoError(t, err)
			at := ui.Point{X: field.Bounds.X + field.Bounds.Width/2, Y: field.Bounds.Y + field.Bounds.Height/2}
			for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
				require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: at}))
			}
			require.NoError(t, c.Perform(ctx, id, ui.AccessibilityActionSelectAll, ""))
			require.NoError(t, c.EnterText(ctx, value+"x"))
			require.NoError(t, c.PressKey(ctx, ui.KeyBackspace, 0))
			require.NoError(t, c.PressKey(ctx, ui.KeyEnter, 0))
			s, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
				n, ok := automationdriver.Find(s, id)
				return ok && n.Value == value
			})
			require.NoError(t, err)
			n, _ := automationdriver.Find(s, id)
			require.True(t, n.Focused)
			_, opened := automationdriver.Find(s, "setting-choice-menu")
			require.False(t, opened, "Return in a widget field opened an Appearance setting")
		}
		smoke.OpenWidgetManager(t, ctx, c)
		activate("widget-settings-add-" + common.MediaPlayerPluginID + "-now-playing")
		single, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			_, found := automationdriver.Find(s, "widget-settings-remove")
			return found
		})
		require.NoError(t, err)
		for _, id := range []string{"widget-settings-left", "widget-settings-right", "widget-width-options"} {
			_, found := automationdriver.Find(single, id)
			require.False(t, found, id)
		}
		if dir := os.Getenv("WOX_SMOKE_ARTIFACT_DIR"); dir != "" {
			smoke.WaitForPresentation(t, ctx, c)
			require.NoError(t, c.Capture(ctx, filepath.Join(dir, "widget-manager.png")))
		}
		require.NoError(t, c.Hide(ctx))
		smoke.ShowLauncher(t, ctx, c)
		var mediaCard ui.AccessibilityNode
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			for _, n := range s.Tree.Nodes {
				if strings.HasPrefix(n.AutomationID, "widget-card-") && n.Value != "" {
					mediaCard = n
					return true
				}
			}
			return false
		})
		require.NoError(t, err)
		require.NoError(t, c.PressKey(ctx, ui.KeyArrowUp, 0))
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			card, _ := automationdriver.Find(s, mediaCard.AutomationID)
			_, more := automationdriver.Find(s, "result-toolbar-more")
			_, primary := automationdriver.FindByAutomationIDPrefix(s, "toolbar-action-"+strings.Replace(mediaCard.AutomationID, "widget-card-", "widget-", 1)+"-")
			return card.Selected && more && primary
		})
		require.NoError(t, err)
		if dir := os.Getenv("WOX_SMOKE_ARTIFACT_DIR"); dir != "" {
			smoke.WaitForPresentation(t, ctx, c)
			require.NoError(t, c.Capture(ctx, filepath.Join(dir, "homepage-media.png")))
		}
		pos := ui.Point{X: mediaCard.Bounds.X + mediaCard.Bounds.Width/2, Y: mediaCard.Bounds.Y + mediaCard.Bounds.Height/2}
		for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
			require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: kind, Button: ui.PointerButtonSecondary, Position: pos}))
		}
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			_, ok := automationdriver.Find(s, "action-"+strings.Replace(mediaCard.AutomationID, "widget-card-", "widget-", 1)+"-refresh")
			return ok
		})
		require.NoError(t, err)
		if dir := os.Getenv("WOX_SMOKE_ARTIFACT_DIR"); dir != "" {
			smoke.WaitForPresentation(t, ctx, c)
			require.NoError(t, c.Capture(ctx, filepath.Join(dir, "homepage-media-actions.png")))
		}
		mediaActions := "action-" + strings.Replace(mediaCard.AutomationID, "widget-card-", "widget-", 1) + "-"
		panel, err := c.Snapshot(ctx)
		require.NoError(t, err)
		for _, cmd := range []string{"shrink", "grow", "move-left", "move-right"} {
			_, ok := automationdriver.Find(panel, mediaActions+cmd)
			require.False(t, ok, cmd)
		}
		activate(mediaActions + "manage")
		activate("widget-settings-remove")
		activate("widget-settings-add-" + common.GlancePluginID + "-system-load")
		activate("widget-settings-add-" + common.ConverterPluginID + "-world-clock")
		pair, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			_, ok := automationdriver.FindByAutomationIDPrefix(s, "widget-divider-")
			return ok
		})
		require.NoError(t, err)
		divider, _ := automationdriver.FindByAutomationIDPrefix(pair, "widget-divider-")
		require.NoError(t, c.Perform(ctx, divider.AutomationID, ui.AccessibilityActionIncrement, ""))
		activate("widget-settings-left")
		configure("zones", "Tokyo, UTC")
		// Wait for both the configured provider data and the final reorder geometry.
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			row, _ := automationdriver.Find(s, "widget-layout-preview")
			var clock, load ui.AccessibilityNode
			for _, n := range s.Tree.Nodes {
				if strings.HasPrefix(n.AutomationID, "preview-widget-card-") {
					if strings.Contains(n.Value, "Tokyo ") {
						clock = n
					}
					if strings.Contains(n.Value, "%") {
						load = n
					}
				}
			}
			return clock.AutomationID != "" && load.AutomationID != "" && clock.Bounds.X == row.Bounds.X && clock.Bounds.X+clock.Bounds.Width < load.Bounds.X
		})
		require.NoError(t, err)
		if dir := os.Getenv("WOX_SMOKE_ARTIFACT_DIR"); dir != "" {
			smoke.WaitForPresentation(t, ctx, c)
			require.NoError(t, c.Capture(ctx, filepath.Join(dir, "homepage-widget-layout.png")))
		}
		activate("widget-settings-add-" + common.ConverterPluginID + "-exchange-rates")
		configure("pairs", "EUR/EUR")
		activate("widget-settings-add-" + common.ClipboardPluginID + "-favorites")
		require.NoError(t, c.Hide(ctx))
		smoke.ShowLauncher(t, ctx, c)
		emptyFavorites := smoke.LocalizedText(t, ctx, c, "plugin_clipboard_widget_no_favorites")
		favorites := smoke.LocalizedText(t, ctx, c, "plugin_clipboard_widget_favorites")
		s, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			var load, clock, rates, clips bool
			for _, n := range s.Tree.Nodes {
				if !strings.HasPrefix(n.AutomationID, "widget-card-") {
					continue
				}
				load = load || strings.Contains(n.Value, "%")
				clock = clock || strings.Contains(n.Value, "Tokyo ") && strings.Contains(n.Value, ":")
				rates = rates || n.Value == "EUR/EUR 1"
				clips = clips || n.Label == emptyFavorites || n.Label == favorites && n.Value != ""
			}
			return load && clock && rates && clips
		})
		require.NoError(t, err)
		smoke.AssertNoDiagnostics(t, s)
		smoke.OpenWidgetManager(t, ctx, c)
		activate("widget-settings-remove")
		activate("widget-settings-add-" + common.MediaPlayerPluginID + "-now-playing")
		require.NoError(t, c.Hide(ctx))
		smoke.ShowLauncher(t, ctx, c)
		media := smoke.LocalizedText(t, ctx, c, "plugin_media_player_widget_now_playing")
		s, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			for _, n := range s.Tree.Nodes {
				if strings.HasPrefix(n.AutomationID, "widget-card-") && n.Label == media && n.Value != "" {
					mediaCard = n
					return true
				}
			}
			return false
		})
		require.NoError(t, err)
		smoke.AssertNoDiagnostics(t, s)
		pos = ui.Point{X: mediaCard.Bounds.X + mediaCard.Bounds.Width/2, Y: mediaCard.Bounds.Y + 6}
		for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
			require.NoError(t, c.Pointer(ctx, ui.PointerEvent{Kind: kind, Button: ui.PointerButtonSecondary, Position: pos}))
		}
		mediaActions = "action-" + strings.Replace(mediaCard.AutomationID, "widget-card-", "widget-", 1) + "-"
		panel, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			_, found := automationdriver.Find(s, mediaActions+"move-left")
			return found
		})
		require.NoError(t, err)
		for _, cmd := range []string{"shrink", "grow"} {
			_, found := automationdriver.Find(panel, mediaActions+cmd)
			require.False(t, found, cmd)
		}
		settingsID := mediaActions + "configure-plugin"
		settingsAction, found := automationdriver.Find(panel, settingsID)
		require.True(t, found)
		require.Equal(t, fmt.Sprintf(smoke.LocalizedText(t, ctx, c, "plugin_sys_open_plugin_settings"), smoke.LocalizedText(t, ctx, c, "plugin_media_player_plugin_name")), settingsAction.Label)
		activate(settingsID)
		_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			node, found := automationdriver.Find(s, "plugin-list-"+common.MediaPlayerPluginID)
			return found && node.Selected
		})
		require.NoError(t, err)
		smoke.OpenWidgetManager(t, ctx, c)
		for range 4 {
			activate("widget-settings-remove")
		}
	})
}
