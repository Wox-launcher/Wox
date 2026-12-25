package launcher

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"wox/common/icons"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

type actionDamageServices struct {
	formTableHostServices
	damage woxui.Rect
	full   bool
}

func (s *actionDamageServices) Invalidate() error                    { s.full = true; return nil }
func (s *actionDamageServices) InvalidateRect(rect woxui.Rect) error { s.damage = rect; return nil }

// Footer clicks must use the current panel selection, even when the last frame
// was built for a different row or the filter temporarily removed every match.
func TestActionPanelFooterFollowsSelection(t *testing.T) {
	app := bindTestApp(&App{
		querySession: queryController{editor: woxui.NewTextEditor("query")},
		resultList: resultController{results: []queryResult{{ID: "doc", Actions: []resultAction{
			{ID: "open", Name: "Open", Hotkey: "enter", IsDefault: true},
			{ID: "copy", Name: "Copy"},
		}}}},
	})
	app.language.translations = map[string]string{"ui_select": "选择", "ui_close": "关闭", "ui_about_menu_guide": "指南"}
	app.imageStore.isDestroyed = func() bool { return true }
	var activated string
	app.actions.activateActionPanelEntry = func(entry actionPanelEntry) { activated = entry.ID }
	services := &actionDamageServices{}
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		return app.buildFooter(app.snapshot(), frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	app.host = host
	defer host.Dispose()
	host.AttachServices(services)
	render := func() map[string]woxui.AccessibilityNode {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 600, Height: 40}, Scale: 1.5})
		buttons := map[string]woxui.AccessibilityNode{}
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.Role == woxui.AccessibilityRoleButton {
				buttons[node.AutomationID] = node
			}
		}
		return buttons
	}
	click := func(node woxui.AccessibilityNode) {
		point := woxui.Point{X: node.Bounds.X + node.Bounds.Width/2, Y: node.Bounds.Y + node.Bounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
	}
	for _, purpose := range []actionPanelPurpose{actionPanelPurposeAbout, actionPanelPurposeResult} {
		app.actions.openActionPanel(purpose)
		buttons := render()
		if buttons["action-panel-select"].Label != "选择" || buttons["action-panel-close"].Label != "关闭" || buttons["result-toolbar-more"].Label != "" || buttons["toolbar-action-result-open-0"].Label != "" {
			t.Fatalf("unexpected panel footer: %+v", buttons)
		}
		app.actions.moveActionSelection(1)
		click(buttons["action-panel-select"])
		want := "result-copy-1"
		if purpose == actionPanelPurposeAbout {
			want = aboutMenuGuideID
		}
		if activated != want {
			t.Fatalf("panel %v activated %q, want %q", purpose, activated, want)
		}
		for _, query := range []string{"zzzz", ""} {
			services.damage = woxui.Rect{}
			app.actions.setActionFilterValue(query)
			if services.damage.X <= 0 || services.damage.Width <= 0 || services.damage.X > buttons["action-panel-close"].Bounds.X {
				t.Fatalf("filter %q should invalidate only the toolbar actions: %v", query, services.damage)
			}
			buttons = render()
			if _, ok := buttons["action-panel-select"]; ok != (query == "") || buttons["action-panel-close"].Label != "关闭" {
				t.Fatalf("filter %q: unexpected buttons %+v", query, buttons)
			}
		}
		click(buttons["action-panel-close"])
		buttons = render()
		if app.actions.actionPanel || buttons["toolbar-action-result-open-0"].Label != "Open" || buttons["result-toolbar-more"].Label == "" || app.querySession.editor.State().Text != "query" {
			t.Fatal("closing the panel should restore the original footer and query")
		}
	}
}

func TestActionPanelSearchHintFollowsPurpose(t *testing.T) {
	app := bindTestApp(&App{})
	app.language.translations = map[string]string{"ui_about_menu_search": "搜索菜单…", "ui_action_panel_search": "搜索操作…"}
	for _, purpose := range []actionPanelPurpose{actionPanelPurposeAbout, actionPanelPurposeResult, actionPanelPurposeToolbar, actionPanelPurposeWidget} {
		panel, _, _ := app.buildActionPanel(viewSnapshot{
			actionPanelPurpose: purpose, actionEntries: []actionPanelEntry{{ID: "open"}}, actionIndices: []int{0},
		}, 600, 480, 60, 40, 1)
		want := "搜索操作…"
		if purpose == actionPanelPurposeAbout {
			want = "搜索菜单…"
		}
		if got := panel.(woxwidget.Stateful).Widget.(launcherview.ActionsProps).FilterHint; got != want {
			t.Fatalf("panel %v: filter hint %q, want %q", purpose, got, want)
		}
	}
}

// TestActionUpdatesRepaintOldAndNewPanelBounds covers typing, clearing, and selection without a native window.
func TestActionUpdatesRepaintOldAndNewPanelBounds(t *testing.T) {
	app := bindTestApp(&App{
		generalSettings: &generalSettingsController{},
		actions: actionPanelController{
			actionPanel:  true,
			actionFilter: woxui.NewTextEditor(""),
		},
		resultList: resultController{results: []queryResult{{Actions: []resultAction{{ID: "open", Name: "Open"}, {ID: "copy", Name: "Copy"}}}}},
	})
	services := &actionDamageServices{}
	app.imageStore.isDestroyed = func() bool { return true }
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		height := float32(200)
		if app.actions.actionFilter.State().Text != "" {
			height = 100
		}
		return woxwidget.Stack{Width: 800, Height: 600, Children: []woxwidget.StackChild{{
			Left: 450, Top: 550 - height,
			Child: woxwidget.Gesture{ID: "action-panel-surface", Child: woxwidget.Container{Width: 300, Height: height, Floating: true}},
		}, {Top: 560, Child: app.buildFooter(app.snapshot(), 800, 40, frame.Scale)}}}
	})
	app.host = host
	host.AttachServices(services)
	defer host.Dispose()
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 800, Height: 600}, Scale: 1.5}
	host.Frame(&woxui.DisplayList{}, frame)
	previousDamage := woxui.Rect{}
	for step, update := range []func(){func() { app.actions.setActionFilterValue("missing") }, func() { app.actions.setActionFilterValue("") }, func() { app.actions.moveActionSelection(1) }, func() { app.actions.selectAction(0) }} {
		services.damage, services.full = woxui.Rect{}, false
		update()
		if services.full || services.damage.Width <= 0 {
			t.Fatalf("action update requested full or no repaint: %+v", services)
		}
		frame.Damage = services.damage
		// The native two-buffer surface also restores the previous frame's damage.
		if previousDamage.Width > 0 {
			top := min(previousDamage.Y, frame.Damage.Y)
			frame.Damage.Y, frame.Damage.Height = top, 550-top
		}
		previousDamage = services.damage
		var list woxui.DisplayList
		host.Frame(&list, frame)
		left, top, bottom := float32(446), float32(346), float32(554)
		if len(list.RenderedFloatingMaterialRects()) > 0 {
			margin := woxui.FloatingMaterialBlurMargin
			left, top, bottom = left-margin, top-margin, bottom+margin
		}
		// Only crossing zero matches changes the footer. Even then the left side must stay clean.
		if step < 2 {
			bottom = 600
		}
		got := list.NativeDamage()
		if got.X != left || got.Y != top || got.X+got.Width < 750 || got.Y+got.Height != bottom {
			t.Fatalf("step %d: action damage = %+v, want panel from (%v, %v) through y=%v", step, got, left, top, bottom)
		}
		// A user can pause before clearing. Let both buffers forget the larger panel.
		if app.actions.actionFilter.State().Text != "" {
			frame.Damage = services.damage
			frame.Damage.Y, frame.Damage.Height = 450, 100
			previousDamage = frame.Damage
			for range 3 {
				host.Frame(&woxui.DisplayList{}, frame)
			}
		}
	}
}

func TestAboutMenuIconsUseMonochromeArtwork(t *testing.T) {
	for _, entry := range aboutMenuEntries("") {
		if entry.IsGroupHeader {
			continue
		}
		if !svgUsesThemeIconColor(entry.Icon) {
			t.Fatalf("%s needs theme-adaptive monochrome artwork", entry.ID)
		}
	}
}

// Check both row tints at large density and 150% display scale. A plugin can reuse a menu ID.
func TestActionPanelIconSizesAndTints(t *testing.T) {
	app := New(false, nil)
	defer app.cancel()
	app.imageStore.isDestroyed = func() bool { return true }
	palette := defaultPalette()
	palette.actionSelectedText = woxui.Color{R: 255, G: 255, B: 255, A: 255}
	menu := map[string]actionPanelEntry{}
	for _, entry := range aboutMenuEntries("") {
		menu[entry.ID] = entry
	}
	result := actionPanelEntry{ID: aboutMenuRedditID, Icon: fromCoreImage(icons.Get(icons.ActionCopy))}
	for _, tc := range []struct {
		purpose actionPanelPurpose
		entry   actionPanelEntry
		icon    string
		logical float32
		pixels  int
	}{
		{actionPanelPurposeAbout, menu[aboutMenuPluginStoreID], icons.MenuPluginStore, 0, 36},
		{actionPanelPurposeAbout, menu[aboutMenuRedditID], icons.BrandRedditMonochrome, 16, 29},
		{actionPanelPurposeResult, result, icons.ActionCopy, 0, 36},
	} {
		source := fromCoreImage(icons.Get(tc.icon))
		normal, selected := &woxui.Image{}, &woxui.Image{}
		normalKey, _, _ := imageAppearanceCacheKey(source, &palette.actionText, tc.pixels, tc.pixels, false, nil)
		selectedKey, _, _ := imageAppearanceCacheKey(source, &palette.actionSelectedText, tc.pixels, tc.pixels, false, nil)
		app.imageStore.images[normalKey], app.imageStore.images[selectedKey] = normal, selected
		panel, _, _ := app.buildActionPanel(viewSnapshot{
			palette: palette, densityMetrics: launcherDensityMetricsFor("large"), actionPanelPurpose: tc.purpose,
			actionEntries: []actionPanelEntry{tc.entry}, actionIndices: []int{0},
		}, 600, 600, 60, 40, 1.5)
		item := panel.(woxwidget.Stateful).Widget.(launcherview.ActionsProps).Items[0]
		if item.IconSize != tc.logical || item.Icon != normal || item.SelectedIcon != selected {
			t.Errorf("%s: expected size %v and both tints rasterized at %d px, got %+v", tc.icon, tc.logical, tc.pixels, item)
		}
	}
}

func TestActionPanelTintsThemeAdaptiveSVGOnly(t *testing.T) {
	for _, name := range []string{icons.ActionCopy, icons.ControlArrowLeft, icons.ControlArrowRight, icons.ControlRemove, icons.ControlAdd, icons.ActionMoveUp, icons.ActionMoveDown, icons.ControlPlayArrow, icons.ControlPause} {
		if !svgUsesThemeIconColor(fromCoreImage(icons.Get(name))) {
			t.Errorf("%s must follow the row text tint", name)
		}
	}
	if svgUsesThemeIconColor(fromCoreImage(icons.Get(icons.PluginApp))) {
		t.Fatal("plugin.app is a brand SVG and must not be flattened by a source-in tint")
	}
	if !svgUsesThemeIconColor(settingControlIconSource("refresh")) {
		t.Fatal("control.refresh must follow the row text tint")
	}
}

func TestWebViewLocalActionPanelEntries(t *testing.T) {
	results := []queryResult{{ID: "webview", Preview: queryPreview{PreviewType: "webview"}}}
	entries := webViewLocalActionPanelEntries(results, 0, "windows", false)
	if len(entries) != 6 {
		t.Fatalf("webview local actions = %d, want 6", len(entries))
	}
	if entries[0].ID != localActionWebViewReloadID || entries[0].Hotkey != primaryHotkey("r") {
		t.Fatalf("reload action = %+v", entries[0])
	}
	if entries[1].ID != localActionWebViewGoBackID || entries[1].Hotkey != primaryHotkey("[") {
		t.Fatalf("back action = %+v", entries[1])
	}
	if entries[2].ID != localActionWebViewGoForwardID || entries[2].Hotkey != primaryHotkey("]") {
		t.Fatalf("forward action = %+v", entries[2])
	}
	if entries[3].ID != localActionWebViewOpenInBrowserID || entries[3].Hotkey != primaryHotkey("o") {
		t.Fatalf("open in browser action = %+v", entries[3])
	}
	if entries[4].ID != localActionWebViewClosePageID || entries[4].Hotkey != primaryHotkey("w") {
		t.Fatalf("close page action = %+v", entries[4])
	}
	if entries[5].ID != localActionWebViewOpenDevToolsID || entries[5].Hotkey != "" {
		t.Fatalf("developer tools action = %+v", entries[5])
	}
	withHide := webViewLocalActionPanelEntries(results, 0, "windows", true)
	if len(withHide) != 7 || withHide[4].ID != localActionWebViewHidePageID || withHide[4].Hotkey != primaryHotkey("h") || withHide[5].ID != localActionWebViewClosePageID {
		t.Fatalf("hide page action = %+v", withHide)
	}
	if unsupported := webViewLocalActionPanelEntries(results, 0, "linux", false); len(unsupported) != 0 {
		t.Fatalf("linux webview local actions = %d, want 0", len(unsupported))
	}
}

func TestActionPanelEntryForHotkeyOpensWebViewInBrowser(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("webview local actions are available on macOS and Windows")
	}
	results := []queryResult{{ID: "webview", Preview: queryPreview{PreviewType: "webview"}}}
	entries := unifiedActionPanelEntries(results, 0, nil)
	modifiers := woxui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		modifiers = woxui.KeyModifierMeta
	}
	entry, matched := actionPanelEntryForHotkey(entries, woxui.KeyEvent{Key: "o", Modifiers: modifiers, Down: true})
	if !matched || entry.ID != localActionWebViewOpenInBrowserID {
		t.Fatalf("Ctrl/Cmd+O = matched=%v entry=%+v, want open in browser", matched, entry)
	}
}

func TestActionPanelEntryForHotkeyClosesWebViewPage(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("webview local actions are available on macOS and Windows")
	}
	results := []queryResult{{ID: "webview", Preview: queryPreview{PreviewType: "webview"}}}
	entries := unifiedActionPanelEntries(results, 0, nil)
	modifiers := woxui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		modifiers = woxui.KeyModifierMeta
	}
	entry, matched := actionPanelEntryForHotkey(entries, woxui.KeyEvent{Key: "w", Modifiers: modifiers, Down: true})
	if !matched || entry.ID != localActionWebViewClosePageID {
		t.Fatalf("Ctrl/Cmd+W = matched=%v entry=%+v, want close webpage", matched, entry)
	}
}

func TestUnifiedActionsReserveWebViewReloadHotkey(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("webview local actions are available on macOS and Windows")
	}
	results := []queryResult{{
		ID: "webview", Preview: queryPreview{PreviewType: "webview"},
		Actions: []resultAction{{ID: "plugin-reload", Hotkey: primaryHotkey("r")}},
	}}
	entries := unifiedActionPanelEntries(results, 0, nil)
	if len(entries) != 7 || entries[0].ID != localActionWebViewReloadID || entries[6].Hotkey != "" {
		t.Fatalf("unified webview actions = %+v", entries)
	}
}

func TestToolbarActionEntriesUsesExplicitVisibility(t *testing.T) {
	entries := []actionPanelEntry{
		{ID: localActionWebViewReloadID, Hotkey: "control+r", ShowInToolbar: true, Source: actionPanelSourceLocal},
		{ID: localActionWebViewOpenDevToolsID, Source: actionPanelSourceLocal},
		{ID: "open", Hotkey: "enter", IsDefault: true, Source: actionPanelSourceResult},
		{ID: "folder", ShowInToolbar: true, Source: actionPanelSourceResult},
		{ID: "message", Hotkey: "control+m", ShowInToolbar: true, Source: actionPanelSourceToolbar},
		{ID: "hidden", Hotkey: "control+d", Source: actionPanelSourceResult},
		{ID: "hidden-local", Hotkey: "control+r", Source: actionPanelSourceLocal},
	}
	withoutMessage := toolbarActionEntries(entries, false)
	if len(withoutMessage) != 3 || withoutMessage[0].ID != localActionWebViewReloadID || withoutMessage[1].ID != "open" || withoutMessage[2].ID != "folder" {
		t.Fatalf("toolbar actions without message = %+v", withoutMessage)
	}
	withMessage := toolbarActionEntries(entries, true)
	if len(withMessage) != 4 || withMessage[0].ID != "open" || withMessage[1].ID != "folder" || withMessage[2].ID != localActionWebViewReloadID || withMessage[3].ID != "message" {
		t.Fatalf("toolbar actions with message = %+v, want result, local, then message shortcuts", withMessage)
	}
}

// TestShowInToolbarPreservesPanelAndHotkeys covers both transports and opt-in secondary actions.
func TestShowInToolbarPreservesPanelAndHotkeys(t *testing.T) {
	for _, actionType := range []string{plugin.QueryResultActionTypeExecute, plugin.QueryResultActionTypeForm} {
		for _, shown := range []bool{false, true} {
			core := plugin.QueryResult{Actions: []plugin.QueryResultAction{
				{Id: "open", Name: "Open", Hotkey: "enter", IsDefault: true, ShowInToolbar: shown},
				{Id: "browse", Name: "Browse folder", Type: actionType, Hotkey: "shift+enter", ShowInToolbar: shown},
				{Id: "copy", Name: "Copy", Hotkey: "ctrl+c"},
			}}
			ui := core.ToUI()
			for _, transport := range []string{"typed", "json"} {
				result := queryResult{ID: "selected"}
				for _, action := range ui.Actions {
					converted := fromCoreResultAction(action)
					if transport == "json" {
						data, err := json.Marshal(action)
						if err != nil {
							t.Fatal(err)
						}
						converted = resultAction{}
						if err := json.Unmarshal(data, &converted); err != nil {
							t.Fatal(err)
						}
					}
					result.Actions = append(result.Actions, converted)
				}
				entries := unifiedActionPanelEntries([]queryResult{result}, 0, nil)
				if len(entries) != 3 || entries[1].ShowInToolbar != shown || !entries[0].IsDefault {
					t.Fatalf("%s: toolbar visibility changed the action panel or default action: %+v", transport, entries)
				}
				if matches := filteredActionIndices(entries, "Browse folder", nil, false); len(matches) != 1 || matches[0] != 1 {
					t.Fatalf("%s: action must remain searchable regardless of toolbar visibility: %v", transport, matches)
				}
				for _, messageVisible := range []bool{false, true} {
					chips := toolbarActionEntries(entries, messageVisible)
					wantCount := 1
					if shown {
						wantCount = 2
					}
					if len(chips) != wantCount || chips[0].ActionIndex != 0 || (shown && chips[1].ActionIndex != 1) {
						t.Fatalf("%s: shown=%t message=%t toolbar=%+v", transport, shown, messageVisible, chips)
					}
				}
				entry, matched := actionPanelEntryForHotkey(entries, woxui.KeyEvent{Key: woxui.KeyEnter, Modifiers: woxui.KeyModifierShift, Down: true})
				if !matched || entry.ActionIndex != 1 || result.Actions[entry.ActionIndex].Type != actionType {
					t.Fatalf("%s: toolbar visibility changed hotkey dispatch: %+v", transport, entry)
				}
			}
		}
	}
}

func TestToolbarPinnedActionKeepsDefaultEnter(t *testing.T) {
	if !toolbarPinnedAction(actionPanelEntry{ID: "open", Hotkey: "enter", IsDefault: true}) {
		t.Fatal("default Enter should stay pinned on the footer")
	}
	if toolbarPinnedAction(actionPanelEntry{ID: "folder", Hotkey: "control+enter"}) {
		t.Fatal("secondary hotkey actions should yield to leftover width")
	}
}

func TestActionPanelEntryForHotkeyMatchesSelectedResultAction(t *testing.T) {
	results := []queryResult{{ID: "selected", Actions: []resultAction{{ID: "delete", Hotkey: "cmd+d"}}}}
	entries := unifiedActionPanelEntries(results, 0, nil)

	entry, matched := actionPanelEntryForHotkey(entries, woxui.KeyEvent{Key: "d", Modifiers: woxui.KeyModifierMeta, Down: true})
	if !matched {
		t.Fatal("Cmd+D did not match the selected result action")
	}
	if entry.Source != actionPanelSourceResult || entry.ResultIndex != 0 || entry.ActionIndex != 0 || entry.ID != "result-delete-0" {
		t.Fatalf("matched entry = %+v, want selected result delete action", entry)
	}
}

func TestActionPanelEntryForHotkeyKeepsToolbarPriority(t *testing.T) {
	results := []queryResult{{ID: "selected", Actions: []resultAction{{ID: "result-delete", Hotkey: "cmd+d"}}}}
	message := &toolbarMessage{ID: "message", Actions: []toolbarMessageAction{{ID: "toolbar-delete", Hotkey: "cmd+d"}}}
	entries := unifiedActionPanelEntries(results, 0, message)

	entry, matched := actionPanelEntryForHotkey(entries, woxui.KeyEvent{Key: "d", Modifiers: woxui.KeyModifierMeta, Down: true})
	if !matched {
		t.Fatal("Cmd+D did not match a unified action")
	}
	if entry.Source != actionPanelSourceToolbar || entry.ToolbarMessageAction.ID != "toolbar-delete" {
		t.Fatalf("matched entry = %+v, want toolbar action", entry)
	}
}

func TestActionPanelEntryForHotkeyIgnoresKeyUp(t *testing.T) {
	entries := []actionPanelEntry{{ID: "result-delete-0", Hotkey: "cmd+d", Source: actionPanelSourceResult}}
	if _, matched := actionPanelEntryForHotkey(entries, woxui.KeyEvent{Key: "d", Modifiers: woxui.KeyModifierMeta}); matched {
		t.Fatal("key-up unexpectedly matched Cmd+D")
	}
}

func TestActionPanelHotkeyUsesConfiguredShortcut(t *testing.T) {
	app := bindTestApp(&App{generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState())})
	if got := app.actionPanelHotkey(); got != setting.DefaultActionPanelHotkey() {
		t.Fatalf("empty setting = %q, want default %q", got, setting.DefaultActionPanelHotkey())
	}
	app.generalSettings.ApplyData(settingsData{ActionPanelHotkey: setting.LegacyActionPanelHotkey()})
	if got := app.actionPanelHotkey(); got != setting.LegacyActionPanelHotkey() {
		t.Fatalf("configured setting = %q, want legacy %q", got, setting.LegacyActionPanelHotkey())
	}
	event := woxui.KeyEvent{Key: "j", Modifiers: woxui.KeyModifierControl, Down: true}
	if runtime.GOOS == "darwin" {
		event.Modifiers = woxui.KeyModifierMeta
	}
	if !hotkeyMatches(app.actionPanelHotkey(), event) {
		t.Fatal("configured primary+J should still toggle the action panel")
	}
}

func TestOnActionKeyIgnoresKeyUp(t *testing.T) {
	app := bindTestApp(&App{actions: actionPanelController{actionPanel: true}})
	if app.actions.onActionKey(woxui.KeyEvent{Key: woxui.KeyArrowDown}) {
		t.Fatal("action panel handled key-up")
	}
}

func TestUnifiedActionPanelEntriesOrdersPluginThenSystem(t *testing.T) {
	results := []queryResult{{
		ID: "emoji",
		Actions: []resultAction{
			{ID: "__system_pin_in_query__", Name: "Pin", IsSystemAction: true},
			{ID: "copy", Name: "Copy"},
			{ID: "__system_reset_ranking__", Name: "Reset", Tail: "+55", IsSystemAction: true},
			{ID: "keyword", Name: "Add keyword"},
		},
	}}
	entries := unifiedActionPanelEntries(results, 0, nil)
	if len(entries) != 4 {
		t.Fatalf("unified entries = %d, want 4", len(entries))
	}
	got := make([]string, len(entries))
	for index, entry := range entries {
		got[index] = entry.ID
		if (entry.ID == "result-copy-1" || entry.ID == "result-keyword-3") && entry.IsSystemAction {
			t.Fatalf("plugin entry %s marked as system", entry.ID)
		}
		if (entry.ID == "result-__system_pin_in_query__-0" || entry.ID == "result-__system_reset_ranking__-2") && !entry.IsSystemAction {
			t.Fatalf("system entry %s missing system flag", entry.ID)
		}
	}
	want := []string{"result-copy-1", "result-keyword-3", "result-__system_pin_in_query__-0", "result-__system_reset_ranking__-2"}
	for index, id := range want {
		if got[index] != id {
			t.Fatalf("unified order = %v, want %v", got, want)
		}
	}
	if entries[0].ActionIndex != 1 || entries[2].ActionIndex != 0 {
		t.Fatalf("action indices = %+v, want original result.Actions positions", entries)
	}
	if entries[3].Tail != "+55" {
		t.Fatalf("reset ranking tail = %q, want +55", entries[3].Tail)
	}
}

func TestActionPanelDisplayItemsInsertsSeparatorWhenBothGroupsVisible(t *testing.T) {
	entries := []actionPanelEntry{
		{ID: "copy", IsSystemAction: false},
		{ID: "keyword", IsSystemAction: false},
		{ID: "pin", IsSystemAction: true},
	}
	items := actionPanelDisplayItems(entries, []int{0, 1, 2}, false, nil)
	if len(items) != 4 || items[2].Kind != launcherview.ActionItemKindSeparator {
		t.Fatalf("grouped items = %+v, want two plugin rows, a separator, then system", items)
	}
	if items[0].ID != "copy" || items[1].ID != "keyword" || items[3].ID != "pin" {
		t.Fatalf("grouped item ids = %+v", items)
	}
}

func TestActionPanelDisplayItemsOmitsSeparatorWhenOnlyOneGroup(t *testing.T) {
	pluginOnly := actionPanelDisplayItems([]actionPanelEntry{{ID: "copy"}, {ID: "keyword"}}, []int{0, 1}, false, nil)
	if len(pluginOnly) != 2 || pluginOnly[0].Kind != launcherview.ActionItemKindAction || pluginOnly[1].Kind != launcherview.ActionItemKindAction {
		t.Fatalf("plugin-only items = %+v, want a flat list", pluginOnly)
	}
	systemOnly := actionPanelDisplayItems([]actionPanelEntry{{ID: "pin", IsSystemAction: true}}, []int{0}, false, nil)
	if len(systemOnly) != 1 || systemOnly[0].Kind != launcherview.ActionItemKindAction {
		t.Fatalf("system-only items = %+v, want a flat list", systemOnly)
	}
}

func TestActionPanelWindowHeightIgnoresFilterWhenGroupsAppear(t *testing.T) {
	entries := []actionPanelEntry{
		{ID: "paste"}, {ID: "copy"}, {ID: "save"}, {ID: "pin", IsSystemAction: true}, {ID: "reset", IsSystemAction: true},
	}
	unfiltered := actionPanelVisibleListHeight(entries, actionPanelUnfilteredIndices(entries))
	filtered := actionPanelVisibleListHeight(entries, []int{0, 3})
	if unfiltered <= filtered {
		t.Fatalf("unfiltered height %v should keep the group divider and stay taller than filtered %v", unfiltered, filtered)
	}
	if unfiltered != float32(3*launcherview.ActionRowHeight+launcherview.ActionGroupDividerHeight+2*launcherview.ActionRowHeight) {
		t.Fatalf("unfiltered grouped height = %v, want three plugin rows, a divider, and two system rows", unfiltered)
	}
}

func TestActionPanelFloatingPlacementCanAnchorLeft(t *testing.T) {
	slot, occlusion := actionPanelFloatingPlacement(18, 600, 80, 40, 320, 400, 20)
	if slot.Left != 18 || occlusion.X != 18 {
		t.Fatalf("left about-menu placement = slot %+v occlusion %+v, want X 18", slot, occlusion)
	}
}

func TestActionPanelFloatingPlacementKeepsSearchPinnedWhenListShrinks(t *testing.T) {
	bottomOffset := launcherview.ActionPanelBottomOffset(10)
	full, _ := actionPanelFloatingPlacement(20, 600, 80, 40, 320, 400, bottomOffset)
	filtered, _ := actionPanelFloatingPlacement(20, 600, 80, 40, 320, 280, bottomOffset)
	if !full.AnchorBottom || !filtered.AnchorBottom {
		t.Fatal("action panel must be bottom-anchored so the search box stays put")
	}
	if full.Bottom != filtered.Bottom || full.Bottom != 40+bottomOffset {
		t.Fatalf("search-box bottom = %v / %v, want a stable toolbar inset %v", full.Bottom, filtered.Bottom, 40+bottomOffset)
	}
}

func TestActionPanelDisplayItemsOmitsSeparatorWhenFilterLeavesOneGroup(t *testing.T) {
	entries := []actionPanelEntry{{ID: "copy"}, {ID: "pin", IsSystemAction: true}}
	items := actionPanelDisplayItems(entries, []int{1}, false, nil)
	if len(items) != 1 || items[0].ID != "pin" || items[0].Kind != launcherview.ActionItemKindAction {
		t.Fatalf("filtered system items = %+v, want no separator", items)
	}
}

func TestFilteredActionIndicesMatchNameAndAliases(t *testing.T) {
	actions := []actionPanelEntry{{Name: "复制路径", SearchAliases: []string{"Copy Path", "文件地址"}}}
	if matches := filteredActionIndices(actions, "复制", nil, true); len(matches) != 1 {
		t.Fatalf("localized action matches = %v, want [0]", matches)
	}
	if matches := filteredActionIndices(actions, "copy", nil, true); len(matches) != 1 {
		t.Fatalf("English action matches = %v, want [0]", matches)
	}
	if matches := filteredActionIndices(actions, "文件地址", nil, true); len(matches) != 1 {
		t.Fatalf("custom alias matches = %v, want [0]", matches)
	}
}

func TestFilteredActionIndicesRanksPrefixAboveScatteredMatch(t *testing.T) {
	actions := []actionPanelEntry{{Name: "Run as Administrator"}, {Name: "Uninstall"}}
	matches := filteredActionIndices(actions, "uninsta", nil, false)
	if len(matches) < 1 || matches[0] != 1 {
		t.Fatalf("filtered order = %v, want Uninstall first", matches)
	}
}

func TestFilteredActionIndicesEmptyQueryKeepsSourceOrder(t *testing.T) {
	actions := []actionPanelEntry{{Name: "Run as Administrator"}, {Name: "Uninstall"}}
	matches := filteredActionIndices(actions, "", nil, false)
	if len(matches) != 2 || matches[0] != 0 || matches[1] != 1 {
		t.Fatalf("empty filter order = %v, want source order", matches)
	}
}

func TestFilteredActionIndicesKeepsSystemActionsAfterPluginMatches(t *testing.T) {
	actions := []actionPanelEntry{{Name: "Pin", IsSystemAction: true}, {Name: "Uninstall"}}
	matches := filteredActionIndices(actions, "in", nil, false)
	if len(matches) != 2 || matches[0] != 1 || matches[1] != 0 {
		t.Fatalf("grouped filter order = %v, want plugin then system", matches)
	}
}

func TestOnResultActionHotkeyHandlesClosedPanel(t *testing.T) {
	app := bindTestApp(&App{
		resultList: resultController{
			selected: 0,
			results:  []queryResult{{ID: "selected", Actions: []resultAction{{ID: "delete", Type: "local", Hotkey: "cmd+d"}}}},
		},
	})
	if !app.actions.onResultActionHotkey(woxui.KeyEvent{Key: "d", Modifiers: woxui.KeyModifierMeta, Down: true}) {
		t.Fatal("closed action panel did not handle Cmd+D")
	}
}

// TestShiftEnterResultActionPrecedesQueryNewline guards the directory-browsing shortcut against editor handling.
func TestShiftEnterResultActionPrecedesQueryNewline(t *testing.T) {
	app := bindTestApp(&App{
		querySession:   queryController{editor: woxui.NewTextEditor("f report")},
		hotkeySettings: newHotkeySettingsController(CommonDeps{}),
		resultList: resultController{
			selected: 0,
			results: []queryResult{{ID: "file", Actions: []resultAction{
				{ID: "browse", Type: "local", Hotkey: "shift+enter", PreventHideAfterAction: true},
			}}},
		},
	})
	if !app.onKey(woxui.KeyEvent{Key: woxui.KeyEnter, Modifiers: woxui.KeyModifierShift, Down: true}) {
		t.Fatal("Shift+Enter browse action was not handled")
	}
	if app.querySession.editor.State().Text != "f report" {
		t.Fatal("Shift+Enter inserted a newline instead of dispatching the result action")
	}
}

func TestOnResultActionHotkeyLeavesDefaultEnterToLauncher(t *testing.T) {
	app := bindTestApp(&App{
		resultList: resultController{
			selected: 0,
			results:  []queryResult{{ID: "selected", Actions: []resultAction{{ID: "default", Type: "local", Hotkey: "enter"}}}},
		},
	})
	if app.actions.onResultActionHotkey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) {
		t.Fatal("result hotkey intercepted the launcher's default Enter handling")
	}
}

// TestActionPanelSearchHidesSeparator keeps matching actions contiguous and restores grouping on clear.
func TestActionPanelSearchHidesSeparator(t *testing.T) {
	entries := []actionPanelEntry{{ID: "open"}, {ID: "settings", IsSystemAction: true}}
	for _, searching := range []bool{false, true, false} {
		items := actionPanelDisplayItems(entries, []int{0, 1}, searching, nil)
		wantCount := 3
		if searching {
			wantCount = 2
		}
		if len(items) != wantCount || items[0].ID != "open" || items[len(items)-1].ID != "settings" {
			t.Fatalf("searching=%v items=%+v", searching, items)
		}
		if !searching && items[1].Kind != launcherview.ActionItemKindSeparator {
			t.Fatal("clearing search did not restore separator")
		}
		if searching && (items[0].Index != 0 || items[1].Index != 1) {
			t.Fatal("search changed action indices")
		}
	}
}

// TestToolbarPanelKeepsMessageActionsSeparateAndTracksLifecycle exercises the shared panel controller.
func TestToolbarPanelKeepsMessageActionsSeparateAndTracksLifecycle(t *testing.T) {
	app := bindTestApp(&App{
		querySession: queryController{editor: woxui.NewTextEditor("")},
		resultList:   resultController{results: []queryResult{{Actions: []resultAction{{ID: "result", Name: "Result"}}}}},
		toolbar:      toolbarController{toolbarMsg: &toolbarMessage{ID: "one", Title: "A long error", Actions: []toolbarMessageAction{{ID: "first", Name: "First"}, {ID: "second", Name: "Second"}}}},
	})
	result := app.resultActionPanelEntries()
	if len(result) != 1 || result[0].Source != actionPanelSourceResult {
		t.Fatalf("result entries: %+v", result)
	}
	modifier := woxui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		modifier = woxui.KeyModifierMeta
	}
	key := woxui.KeyEvent{Key: "t", Modifiers: modifier, Down: true}
	if !app.actions.onActionKey(key) || app.actions.actionPanelPurpose != actionPanelPurposeToolbar {
		t.Fatal("message shortcut did not open the panel")
	}
	entries := app.actions.currentActionPanelEntries()
	if len(entries) != 3 || entries[0].Name != "First" || entries[1].Name != "Second" || entries[2].ID != "toolbar-copy-message" {
		t.Fatalf("toolbar entries: %+v", entries)
	}
	if got := actionPanelHeaderLabel(viewSnapshot{actionPanelPurpose: actionPanelPurposeToolbar, toolbarMsg: app.toolbar.toolbarMsg}, "Actions", "About"); got != "Actions" {
		t.Fatalf("header = %q", got)
	}
	app.actions.toggleActionPanel()
	if app.actions.actionPanelPurpose != actionPanelPurposeResult {
		t.Fatal("result panel did not replace message panel")
	}
	app.toggleToolbarPanel()
	if !app.actions.onActionKey(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true}) || app.actions.actionPanel {
		t.Fatal("escape did not close message panel")
	}
	app.toggleToolbarPanel()
	app.toolbar.applyToolbarMessage(toolbarMessage{ID: "two", Title: "Replacement"})
	if app.actions.actionPanel {
		t.Fatal("replacing the message must close its panel")
	}
}

func TestToolbarPanelShortcutRequiresActions(t *testing.T) {
	app := bindTestApp(&App{toolbar: toolbarController{toolbarMsg: &toolbarMessage{ID: "msg", Title: "Status"}}})
	modifier := woxui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		modifier = woxui.KeyModifierMeta
	}
	if app.actions.onActionKey(woxui.KeyEvent{Key: "t", Modifiers: modifier, Down: true}) {
		t.Fatal("message without actions must not claim the shortcut")
	}
}

func TestCopyToolbarMessageUsesFullText(t *testing.T) {
	const message = "A long error that does not fit in the toolbar but must be copied in full"
	app := bindTestApp(&App{querySession: queryController{editor: woxui.NewTextEditor("")}, toolbar: toolbarController{toolbarMsg: &toolbarMessage{ID: "error", Title: message, Actions: []toolbarMessageAction{{ID: "action"}}}}})
	copied := ""
	app.toolbar.writeClipboard = func(text string) error { copied = text; return nil }
	app.toggleToolbarPanel()
	app.copyToolbarMessage()
	if copied != message || app.actions.actionPanel {
		t.Fatalf("copied %q; panel open %v", copied, app.actions.actionPanel)
	}
}

func TestToolbarPanelShortcutOverridesConflictingActionLabels(t *testing.T) {
	hotkey := primaryHotkey("t")
	message := &toolbarMessage{ID: "msg", Title: "Status", Actions: []toolbarMessageAction{{ID: "toolbar", Hotkey: hotkey}}}
	results := []queryResult{{Actions: []resultAction{{ID: "result", Hotkey: hotkey}}}}
	entries := unifiedActionPanelEntries(results, 0, message)
	if len(entries) != 2 || entries[0].Hotkey != "" || entries[1].Hotkey != "" {
		t.Fatalf("conflicting shortcuts remain visible: %+v", entries)
	}
	entries = unifiedActionPanelEntries(results, 0, nil)
	if len(entries) != 1 || entries[0].Hotkey != hotkey {
		t.Fatalf("result shortcut not restored: %+v", entries)
	}
}

func TestInjectedActionsPanelGroupingAndFilter(t *testing.T) {
	rows := []queryResult{{ID: "row", Actions: []resultAction{
		{ID: "system", Name: "Settings", IsSystemAction: true},
		{ID: "native", Name: "Open", IsDefault: true},
		{ID: "injected", Name: "Save", SearchAliases: []string{"Notes"}, IsInjectedAction: true},
	}}}
	entries := unifiedActionPanelEntries(rows, 0, nil)
	if len(entries) != 3 || !entries[0].IsDefault || !entries[1].IsInjectedAction || !entries[2].IsSystemAction {
		t.Fatalf("panel order = %+v", entries)
	}
	items := actionPanelDisplayItems(entries, actionPanelUnfilteredIndices(entries), false, nil)
	if len(items) != 5 || items[1].Kind != launcherview.ActionItemKindSeparator || items[3].Kind != launcherview.ActionItemKindSeparator {
		t.Fatalf("display items = %+v", items)
	}
	noNative := unifiedActionPanelEntries([]queryResult{{ID: "row", Actions: []resultAction{
		{ID: "system", Name: "Settings", IsSystemAction: true},
		{ID: "injected", Name: "Save", SearchAliases: []string{"Notes"}, IsInjectedAction: true},
	}}}, 0, nil)
	noNativeItems := actionPanelDisplayItems(noNative, actionPanelUnfilteredIndices(noNative), false, nil)
	if len(noNativeItems) != 3 || noNativeItems[0].Kind != launcherview.ActionItemKindAction || noNativeItems[1].Kind != launcherview.ActionItemKindSeparator || noNativeItems[2].Kind != launcherview.ActionItemKindAction {
		t.Fatalf("no-native display items = %+v", noNativeItems)
	}
	filtered := actionPanelDisplayItems(entries, filteredActionIndices(entries, "notes", nil, false), true, nil)
	if len(filtered) != 1 || filtered[0].ID != entries[1].ID {
		t.Fatalf("filtered = %+v", filtered)
	}
	if toolbar := toolbarActionEntries(entries, false); len(toolbar) != 1 || !toolbar[0].IsDefault {
		t.Fatalf("toolbar = %+v", toolbar)
	}
}

type deferredRestoreActionServices struct {
	contract.Services
	called chan struct{}
}

func (s *deferredRestoreActionServices) ResolveDefaultAction(context.Context, string, string, string) (plugin.QueryResultUI, string, error) {
	close(s.called)
	return plugin.QueryResultUI{
		Id:    "mru-row",
		Title: "Live Title",
		Actions: []plugin.QueryResultActionUI{
			{Id: "real-open", Name: "Open Live", IsDefault: true},
			{Id: "real-copy", Name: "Copy Live"},
		},
	}, "real-open", nil
}

func TestRestoreDeferredResultOnActionPanelOpen(t *testing.T) {
	services := &deferredRestoreActionServices{called: make(chan struct{})}
	app := bindTestApp(&App{
		lifecycleCtx:    context.Background(),
		sessionID:       "main",
		services:        services,
		generalSettings: &generalSettingsController{},
		querySession:    queryController{query: plainQuery{QueryID: "q-mru"}},
		resultList: resultController{
			resultsQueryID: "q-mru",
			selected:       0,
			results: []queryResult{{
				ID:      "mru-row",
				QueryID: "q-mru",
				Title:   "Cached Title",
				Actions: []resultAction{{ID: plugin.RestoreDefaultActionID, Name: "Execute", IsDefault: true, RestoreDefault: true}},
			}},
		},
	})

	app.actions.openActionPanel(actionPanelPurposeResult)

	select {
	case <-services.called:
	case <-time.After(2 * time.Second):
		t.Fatal("expected ResolveDefaultAction to be called when opening Action Panel")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if app.resultList.results[0].Title == "Live Title" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := app.resultList.results[0].Title; got != "Live Title" {
		t.Fatalf("restored title = %q, want %q", got, "Live Title")
	}
	entries := app.resultActionPanelEntries()
	if len(entries) != 2 || entries[0].Name != "Open Live" || entries[1].Name != "Copy Live" {
		t.Fatalf("restored action panel entries = %+v", entries)
	}
}
