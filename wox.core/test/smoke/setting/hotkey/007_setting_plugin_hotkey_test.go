//go:build wox_ui_smoke

package hotkey

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"wox/setting"
	"wox/test/automationdriver"
	"wox/test/smoke"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const fixtureID = "0cb0d21c-45ce-4fe0-987e-24d645eca58c"

// Test007SettingPluginHotkey verifies a plugin draft stays local until saved and both settings pages see the same row.
func Test007SettingPluginHotkey(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		const add = "plugin-settings-field-0-hotkey-0-add"
		const field = "form-table-row-field-0"
		const save = "form-table-row-save"
		wait := func(id string, present bool) woxwidget.AutomationSnapshot {
			t.Helper()
			snapshot, err := client.WaitFor(ctx, func(s woxwidget.AutomationSnapshot) bool {
				_, found := automationdriver.Find(s, id)
				return found == present
			})
			if err != nil {
				t.Fatalf("wait for %s present=%t: %v", id, present, err)
			}
			return snapshot
		}
		click := func(id string) {
			t.Helper()
			wait(id, true)
			if err := client.Perform(ctx, id, woxui.AccessibilityActionActivate, ""); err != nil {
				t.Fatalf("activate %s: %v", id, err)
			}
		}
		removeQueryHotkey(t, client)
		t.Cleanup(func() { removeQueryHotkey(t, client) })
		smoke.OpenInstalledPluginSettings(t, ctx, client, fixtureID)
		const headerID = "plugin-settings-field-0-header-1"
		header, _ := automationdriver.Find(wait(headerID, true), headerID)
		if !strings.Contains(header.Description, " → ") || strings.Contains(header.Description, "%s") {
			t.Fatalf("missing localized hotkey management path: %q", header.Description)
		}
		if _, err := client.MovePointerTo(ctx, headerID); err != nil {
			t.Fatal(err)
		}
		help, _ := automationdriver.Find(wait(headerID+"/hint", true), headerID+"/hint")
		if help.Label != header.Description {
			t.Fatalf("hotkey column hint = %q, want %q", help.Label, header.Description)
		}
		if err := client.LeavePointer(ctx); err != nil {
			t.Fatal(err)
		}
		click(add)
		s := wait("form-table-row-field-1", true)
		smoke.AssertNoDiagnostics(t, s)
		const queryID = "plugin-hotkey-query"
		query, found := automationdriver.Find(s, queryID)
		recorder, _ := automationdriver.Find(s, field)
		if !found || !query.ReadOnly || query.Value != "wox-smoke" || query.Bounds.Y >= recorder.Bounds.Y {
			t.Fatalf("expected a read-only query above the recorder: %+v", query)
		}
		description, found := automationdriver.Find(s, queryID+"-description")
		if !found || description.Label == "" || description.Bounds.X != query.Bounds.X ||
			description.Bounds.Y < query.Bounds.Y+query.Bounds.Height || description.Bounds.Y+description.Bounds.Height > recorder.Bounds.Y {
			t.Fatalf("expected inline help below the query before hovering: %+v", description)
		}
		const manage = "plugin-hotkey-management-link"
		hint, found := automationdriver.Find(s, manage)
		if !found || hint.Role != woxui.AccessibilityRoleLink || !strings.Contains(hint.Label, " → ") {
			t.Fatalf("missing management path in plugin shortcut dialog: %q", hint.Label)
		}
		if _, ok := automationdriver.Find(s, "form-table-row-field-2"); ok {
			t.Fatal("compact dialog has extra fields")
		}
		click(manage)
		wait(save, false)
		wait(queryHotkeyTableID+"-add", true)
		smoke.OpenInstalledPluginSettings(t, ctx, client, fixtureID)
		logPath := queryHotkeyLogPath(t)
		offset := queryHotkeyLogSize(t, logPath)
		click(add)
		wait(field, true)
		smoke.WaitForFile(t, ctx, logPath, func(data []byte) bool {
			return int64(len(data)) >= offset && strings.Contains(string(data[offset:]), "hotkey UI capability: current=true")
		})
		if err := client.PressKey(ctx, woxui.Key("f12"), woxui.KeyModifierControl|woxui.KeyModifierAlt); err != nil {
			t.Fatal(err)
		}
		if _, err := client.WaitFor(ctx, func(s woxwidget.AutomationSnapshot) bool {
			key, found := automationdriver.Find(s, field)
			return found && sameQueryChord(key.Value, queryHotkeyChord)
		}); err != nil {
			t.Fatalf("record chord: %v", err)
		}
		click(save)
		wait(save, false)
		openQueryHotkeySettings(t, ctx, client)
		index := waitForQueryHotkeyRow(t, ctx, client)
		cellID := fmt.Sprintf("%s-row-%d-cell-2", queryHotkeyTableID, index)
		row, _ := automationdriver.Find(wait(cellID, true), cellID)
		if row.Value != "wox-smoke " {
			t.Fatalf("saved query %q lost its trigger or trailing space", row.Value)
		}
		smoke.OpenInstalledPluginSettings(t, ctx, client, fixtureID)
		edit := fmt.Sprintf("plugin-settings-field-0-hotkey-0-%d", index)
		click(edit)
		shortcut, _ := automationdriver.Find(wait(field, true), field)
		if !sameQueryChord(shortcut.Value, queryHotkeyChord) {
			t.Fatalf("plugin page shows %q", shortcut.Value)
		}
		click("form-table-row-cancel")
		wait(save, false)
		for _, keyword := range []string{"wox-smoke-renamed", "wox-smoke"} {
			click("plugin-settings-field-0-row-0-edit")
			wait(field, true)
			if err := client.Perform(ctx, field, woxui.AccessibilityActionSetValue, keyword); err != nil {
				t.Fatal(err)
			}
			click(save)
			wait(save, false)
			openQueryHotkeySettings(t, ctx, client)
			row, _ := automationdriver.Find(wait(cellID, true), cellID)
			if row.Value != keyword+" " {
				t.Fatalf("query after renaming to %q = %q", keyword, row.Value)
			}
			smoke.OpenInstalledPluginSettings(t, ctx, client, fixtureID)
			wait(edit, true)
		}
		removeQueryHotkey(t, client)
		smoke.OpenInstalledPluginSettings(t, ctx, client, fixtureID)
		wait(add, true)
		wait(edit, false)
	})
}

// Test007SettingPluginCommandHotkey exercises a saved command through the launcher's normal and silent dispatch paths.
func Test007SettingPluginCommandHotkey(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		t.Cleanup(func() { removeQueryHotkey(t, client) })
		if err := client.UpsertQueryHotkey(ctx, setting.QueryHotkey{Query: queryHotkeyQuery, Hotkey: queryHotkeyChord}); err != nil {
			t.Fatal(err)
		}
		if err := client.TriggerQueryHotkey(ctx, queryHotkeyChord); err != nil {
			t.Fatal(err)
		}
		if _, err := client.WaitFor(ctx, func(s woxwidget.AutomationSnapshot) bool {
			return smoke.HasLauncherResultLabel(s, queryHotkeyResult)
		}); err != nil {
			t.Fatalf("show command result: %v", err)
		}
		hideLauncher(t, ctx, client)
		smoke.OpenInstalledPluginSettings(t, ctx, client, fixtureID)
		// Check the header first, before scrolling can move it offscreen.
		snapshot, err := client.WaitFor(ctx, func(s woxwidget.AutomationSnapshot) bool {
			header, found := automationdriver.Find(s, "plugin-commands-header-2")
			return found && strings.Contains(header.Description, " → ")
		})
		if err != nil {
			t.Fatalf("missing command hotkey column hint: %v", err)
		}
		findCommandShortcut := func(s woxwidget.AutomationSnapshot) (string, bool) {
			for _, n := range s.Tree.Nodes {
				if strings.HasPrefix(n.AutomationID, "plugin-commands-hotkey-") && !strings.HasSuffix(n.AutomationID, "-add") {
					return n.AutomationID, true
				}
			}
			return "", false
		}
		var edit string
		// Expanded plugin tables virtualize offscreen rows via LazyList; scroll in steps until the bound command row materializes.
		for range 20 {
			if id, ok := findCommandShortcut(snapshot); ok {
				edit = id
				break
			}
			rows, found := automationdriver.Find(snapshot, "plugin-commands-data-rows")
			window, winFound := automationdriver.Find(snapshot, "settings.window")
			if !found || !winFound {
				t.Fatalf("find command shortcut: missing plugin-commands table or settings window")
			}
			var start, end, total int
			if n, scanErr := fmt.Sscanf(rows.Value, "%d-%d/%d", &start, &end, &total); scanErr != nil || n != 3 {
				t.Fatalf("find command shortcut: invalid plugin-commands range %q", rows.Value)
			}
			if end >= total {
				t.Fatalf("find command shortcut: reached end of plugin-commands (%s) without finding bound hotkey", rows.Value)
			}
			prevValue, prevY := rows.Value, rows.Bounds.Y
			center := woxui.Point{X: rows.Bounds.X + rows.Bounds.Width/2, Y: window.Bounds.Y + window.Bounds.Height/2}
			step := max(float32(120), window.Bounds.Height*0.4)
			if err := client.Pointer(ctx, woxui.PointerEvent{Kind: woxui.PointerScroll, Position: center, Scroll: woxui.Point{Y: -step}}); err != nil {
				t.Fatalf("scroll plugin-commands table: %v", err)
			}
			snapshot, err = client.WaitFor(ctx, func(s woxwidget.AutomationSnapshot) bool {
				if _, ok := findCommandShortcut(s); ok {
					return true
				}
				r, ok := automationdriver.Find(s, "plugin-commands-data-rows")
				return ok && (r.Value != prevValue || r.Bounds.Y != prevY)
			})
			if err != nil {
				t.Fatalf("find command shortcut after scroll: %v", err)
			}
		}
		if edit == "" {
			t.Fatalf("find command shortcut: bound hotkey not found after scrolling")
		}
		if err := client.Perform(ctx, edit, woxui.AccessibilityActionActivate, ""); err != nil {
			t.Fatal(err)
		}
		const silent = "form-table-row-field-1"
		if _, err := client.WaitFor(ctx, func(s woxwidget.AutomationSnapshot) bool {
			n, found := automationdriver.Find(s, silent)
			query, ok := automationdriver.Find(s, "plugin-hotkey-query")
			return found && !n.Checked && ok && query.Value == strings.TrimSpace(queryHotkeyQuery)
		}); err != nil {
			t.Fatalf("wait for unchecked silent option: %v", err)
		}
		if err := client.Perform(ctx, silent, woxui.AccessibilityActionToggle, ""); err != nil {
			t.Fatal(err)
		}
		if err := client.Perform(ctx, "form-table-row-save", woxui.AccessibilityActionActivate, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := client.WaitFor(ctx, func(s woxwidget.AutomationSnapshot) bool {
			_, editing := automationdriver.Find(s, "form-table-row-save")
			return !editing
		}); err != nil {
			t.Fatalf("save command shortcut: %v", err)
		}
		hideLauncher(t, ctx, client)
		logPath := queryHotkeyLogPath(t)
		offset := queryHotkeyLogSize(t, logPath)
		if err := client.TriggerQueryHotkey(ctx, queryHotkeyChord); err != nil {
			t.Fatal(err)
		}
		smoke.WaitForFile(t, ctx, logPath, func(data []byte) bool {
			return int64(len(data)) >= offset && strings.Contains(string(data[offset:]), queryHotkeyRunLog)
		})
		if state, err := client.WindowState(ctx, "primary"); err != nil || state.Visible {
			t.Fatalf("expected hidden launcher, got %+v, %v", state, err)
		}
	})
}
