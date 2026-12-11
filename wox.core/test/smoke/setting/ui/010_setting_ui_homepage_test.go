//go:build wox_ui_smoke

package ui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"wox/common"
	"wox/test/automationdriver"
	"wox/test/smoke"
	ui "wox/ui/runtime"
	"wox/ui/widget"

	"github.com/stretchr/testify/require"
)

// Exercise both switches through Settings and restore a manually added result after hiding it.
func Test010SettingUIHomepage(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, c *automationdriver.Client) {
		const query = "wox-smoke result-binding "
		const title = "Result binding fixture"
		const results = "ShowHomepageResults"
		activate := func(id string) {
			t.Helper()
			_, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool { n, ok := automationdriver.Find(s, id); return ok && n.Enabled })
			require.NoError(t, err)
			require.NoError(t, c.Perform(ctx, id, ui.AccessibilityActionActivate, ""))
		}
		smoke.ShowLauncher(t, ctx, c)
		search := smoke.SetLauncherQueryAndWaitComplete(t, ctx, c, query)
		searchRow, ok := automationdriver.FindByAutomationIDPrefix(search, "launcher.result.")
		require.True(t, ok)
		list, ok := automationdriver.Find(search, "launcher.results")
		require.True(t, ok)
		searchToolbar, ok := automationdriver.Find(search, "launcher.toolbar")
		require.True(t, ok)
		topGutter := searchRow.Bounds.Y - list.Bounds.Y
		bottomGutter := searchToolbar.Bounds.Y - (searchRow.Bounds.Y + searchRow.Bounds.Height)
		panel := smoke.OpenResultActionPanel(t, ctx, c)
		_, alreadySaved := automationdriver.FindByAutomationIDPrefix(panel, "action-result-__system_remove_from_homepage__-")
		if !alreadySaved {
			smoke.ActivateSelectedResultAction(t, ctx, c, "action-result-__system_add_to_homepage__-")
		}
		require.NoError(t, c.Hide(ctx))
		previous := smoke.OpenSettingsAndReadSwitch(t, ctx, c, "/appearance", results)
		s, err := c.Snapshot(ctx)
		require.NoError(t, err)
		toggle, ok := automationdriver.Find(s, "widget-enable")
		require.True(t, ok)
		activate("widget-settings-manage")
		const wallCards = 9 // Three rows underneath the toolbar menu.
		for range wallCards {
			activate("widget-settings-add-" + common.GlancePluginID + "-memory")
		}
		s, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			_, ok := automationdriver.FindByAutomationIDPrefix(s, "preview-widget-card-")
			return ok
		})
		require.NoError(t, err)
		card, _ := automationdriver.FindByAutomationIDPrefix(s, "preview-widget-card-")
		cardID := strings.TrimPrefix(card.AutomationID, "preview-")
		for _, pair := range []struct{ widgets, results bool }{{true, true}, {true, false}, {false, false}, {false, true}} {
			smoke.OpenSettingsAndReadSwitch(t, ctx, c, "/appearance", results)
			s, err = c.Snapshot(ctx)
			require.NoError(t, err)
			current, ok := automationdriver.Find(s, "widget-enable")
			require.True(t, ok)
			if current.Checked != pair.widgets {
				activate("widget-enable")
			}
			smoke.SetSettingSwitch(t, ctx, c, results, pair.results)
			require.NoError(t, c.Hide(ctx))
			smoke.ShowLauncher(t, ctx, c)
			smoke.ReplaceLauncherQuery(t, ctx, c, query)
			smoke.SetLauncherQueryAndWaitComplete(t, ctx, c, "")
			s, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
				state, ok := automationdriver.Find(s, "launcher.results")
				if !ok || state.Value != "complete" {
					return false
				}
				_, hasCard := automationdriver.Find(s, cardID)
				hasResult := false
				for _, n := range s.Tree.Nodes {
					if strings.HasPrefix(n.AutomationID, "launcher.result.") && n.Label == title {
						hasResult = true
					}
				}
				return hasCard == pair.widgets && hasResult == pair.results
			})
			require.NoError(t, err, "widgets=%v results=%v", pair.widgets, pair.results)
			if pair.widgets {
				wall, ok := automationdriver.Find(s, "launcher.homepage")
				require.True(t, ok)
				toolbar, ok := automationdriver.Find(s, "launcher.toolbar")
				require.True(t, ok)
				firstTop, lastBottom := toolbar.Bounds.Y, wall.Bounds.Y
				left, right := wall.Bounds.X+wall.Bounds.Width, wall.Bounds.X
				for _, n := range s.Tree.Nodes {
					if strings.HasPrefix(n.AutomationID, "widget-card-") {
						firstTop = min(firstTop, n.Bounds.Y)
						lastBottom = max(lastBottom, n.Bounds.Y+n.Bounds.Height)
						left = min(left, n.Bounds.X)
						right = max(right, n.Bounds.X+n.Bounds.Width)
					}
				}
				require.InDelta(t, topGutter, firstTop-wall.Bounds.Y, 1, "top edges of cards and search results")
				require.InDelta(t, searchRow.Bounds.X, left, .5, "left edges of cards and search results")
				require.InDelta(t, searchRow.Bounds.X+searchRow.Bounds.Width, right, .5, "right edges of cards and search results")
				if pair.results {
					first, ok := automationdriver.FindByAutomationIDPrefix(s, "launcher.result.")
					require.True(t, ok)
					require.InDelta(t, topGutter, first.Bounds.Y-lastBottom, 1, "gap from the last card to the first result")
				} else {
					require.InDelta(t, bottomGutter, toolbar.Bounds.Y-lastBottom, 1, "bottom edges of cards and search results")
					assertHomepageAboutMenuOverlaysWall(t, ctx, c, s)
				}
			}
		}
		if !alreadySaved {
			smoke.ReplaceLauncherQuery(t, ctx, c, query)
			smoke.ActivateSelectedResultAction(t, ctx, c, "action-result-__system_remove_from_homepage__-")
		}
		smoke.OpenSettingsAndReadSwitch(t, ctx, c, "/appearance", results)
		smoke.SetSettingSwitch(t, ctx, c, results, previous)
		if toggle.Checked {
			activate("widget-enable")
		}
		activate("widget-settings-manage")
		for range wallCards {
			activate("widget-settings-remove")
		}
	})
}

// The menu expands a compact homepage and shares that space with the widget wall.
func assertHomepageAboutMenuOverlaysWall(t *testing.T, ctx context.Context, c *automationdriver.Client, before widget.AutomationSnapshot) {
	t.Helper()
	toolbar, ok := automationdriver.Find(before, "launcher.toolbar")
	require.True(t, ok)
	require.NoError(t, c.Perform(ctx, "launcher.toolbar.about-menu", ui.AccessibilityActionActivate, ""))
	s, err := c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
		search, ok := automationdriver.Find(s, "action-search")
		footer, found := automationdriver.Find(s, "launcher.toolbar")
		return ok && search.Focused && found && footer.Bounds.Y > toolbar.Bounds.Y
	})
	require.NoError(t, err, "menu should expand the compact homepage")
	openToolbar, _ := automationdriver.Find(s, "launcher.toolbar")
	feedback, ok := automationdriver.Find(s, "action-about-feedback")
	require.True(t, ok)
	require.True(t, slices.ContainsFunc(s.Tree.Nodes, func(n ui.AccessibilityNode) bool {
		a, b := feedback.Bounds, n.Bounds
		return strings.HasPrefix(n.AutomationID, "widget-card-") &&
			max(a.X, b.X) < min(a.X+a.Width, b.X+b.Width) && max(a.Y, b.Y) < min(a.Y+a.Height, b.Y+b.Height)
	}), "first menu action must overlay a card")
	require.NoError(t, c.PressKey(ctx, ui.KeyArrowUp, 0))
	_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
		last, ok := automationdriver.Find(s, "action-about-discord")
		filter, found := automationdriver.Find(s, "action-search")
		return ok && found && last.Selected && last.Bounds.Y+last.Bounds.Height <= filter.Bounds.Y
	})
	require.NoError(t, err, "last menu action must be visible above the filter")
	require.NoError(t, c.Perform(ctx, "action-search", ui.AccessibilityActionSetValue, "Discord"))
	_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
		search, ok := automationdriver.Find(s, "action-search")
		footer, found := automationdriver.Find(s, "launcher.toolbar")
		return ok && found && search.Value == "Discord" && footer.Bounds == openToolbar.Bounds
	})
	require.NoError(t, err, "filtering must keep the expanded height")
	require.NoError(t, c.PressKey(ctx, ui.KeyEscape, 0))
	_, err = c.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
		_, open := automationdriver.Find(s, "action-search")
		footer, ok := automationdriver.Find(s, "launcher.toolbar")
		return !open && ok && footer.Bounds == toolbar.Bounds
	})
	require.NoError(t, err, "closing the menu must restore the compact homepage")
}
