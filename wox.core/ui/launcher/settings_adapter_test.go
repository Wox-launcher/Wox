package launcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"wox/resource"
	"wox/setting"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Build the same visible rows as the live page without transient editor state.
func settingItems(tab string, data settingsData) []settingItem {
	return settingItemsForSnapshot(settingsSnapshot{tab: tab, general: generalSettingsSnapshot{Data: data}})
}

func TestSettingsRailKeepsCachedIconWhileSelectedTintLoads(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	palette := settingsPalette()
	cacheKey := func(source woxImage, tint woxui.Color, size int) string {
		return fmt.Sprintf("%s-svg-%d-tint-%02x%02x%02x%02x", imageKey(source), size, tint.R, tint.G, tint.B, tint.A)
	}
	for _, spec := range settingNavSpecs(false) {
		source := settingNavIconSource(spec.id)
		if source.ImageData == "" {
			continue
		}
		icon := &woxui.Image{}
		app.imageStore.images[cacheKey(source, palette.TextSecondary, 18)] = icon
	}
	selectedSource := settingNavIconSource("ui")
	normalIcon := app.imageStore.images[cacheKey(selectedSource, palette.TextSecondary, 18)]
	app.imageStore.imageRequested[cacheKey(selectedSource, palette.SelectionText, 18)] = selectedSource.ImageData
	searchSource := settingControlIconSource("search")
	app.imageStore.images[cacheKey(searchSource, palette.TextSecondary, 18)] = &woxui.Image{}

	rail := app.buildSettingsRail(settingsSnapshot{tab: "appearance", palette: palette}, 260, 600, 1).(woxwidget.Stack)
	railContainer := rail.Children[0].Child.(woxwidget.Container)
	railContent := railContainer.Child.(woxwidget.LayoutBuilder).Build(woxui.Size{
		Width: railContainer.Width - railContainer.Padding.Left - railContainer.Padding.Right, Height: railContainer.Height - railContainer.Padding.Top - railContainer.Padding.Bottom,
	}).(woxwidget.Flex)
	navigation := railContent.Children[1].(woxwidget.Stack)
	scroll := navigation.Children[0].Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Flex)
	stateful := rows.Children[1].(woxwidget.Semantics).Child.(woxwidget.Focusable).Child.(woxwidget.Stateful)
	row := stateful.CreateState().Build(woxwidget.StateContext{}, stateful.Widget).(woxwidget.Gesture).Child.(woxwidget.Container)
	icon := row.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Image)

	if icon.Source != normalIcon {
		t.Fatalf("selected navigation icon = %p, want cached SVG %p while the selected tint loads", icon.Source, normalIcon)
	}
}

func TestSettingsSearchSelectedBuiltInIconUsesSelectedTextColor(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	palette := settingsPalette()
	palette.SelectionText = woxui.Color{R: 241, G: 242, B: 243, A: 255}
	source := settingControlIconSource("tune")
	key := fmt.Sprintf("%s-svg-%d-tint-%02x%02x%02x%02x", imageKey(source), 24, palette.SelectionText.R, palette.SelectionText.G, palette.SelectionText.B, palette.SelectionText.A)
	selectedIcon := &woxui.Image{}
	app.imageStore.images[key] = selectedIcon
	snapshot := settingsSnapshot{palette: palette, search: settingsSearchSnapshot{Query: woxui.TextEditingState{Text: "font"}}}

	panel := app.buildSettingsSearchResultPanel(snapshot, 240, 200, 1).(woxwidget.Container)
	props := panel.Child.(woxwidget.LayoutBuilder).Build(woxui.Size{
		Width: panel.Width - panel.Padding.Left - panel.Padding.Right, Height: panel.Height - panel.Padding.Top - panel.Padding.Bottom,
	}).(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	row := props.Content.(woxwidget.Flex).Children[0].(woxwidget.Gesture).Child.(woxwidget.Container)
	icon := row.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Image)

	if icon.Source != selectedIcon {
		t.Fatalf("selected settings search icon = %p, want selected text tint %p", icon.Source, selectedIcon)
	}
}

func TestSettingNavPlacesHotkeyAboveAI(t *testing.T) {
	var ids []string
	for _, spec := range settingNavSpecs(false) {
		ids = append(ids, spec.id)
	}
	hotkey := -1
	ai := -1
	for index, id := range ids {
		if id == "hotkey" {
			hotkey = index
		}
		if id == "ai" {
			ai = index
		}
		if id == "network" {
			t.Fatal("network should not remain in the settings sidebar after proxy moved to General")
		}
	}
	if hotkey < 0 || ai < 0 || hotkey != ai-1 {
		t.Fatalf("sidebar order = %v, want hotkey immediately above AI", ids)
	}
	if settingTabForPath("/hotkeys") != "hotkey" {
		t.Fatalf("hotkeys path = %q, want hotkey", settingTabForPath("/hotkeys"))
	}
	if settingTabForPath("/network") != "general" {
		t.Fatalf("legacy network path = %q, want general", settingTabForPath("/network"))
	}
}

func TestGeneralSettingsPlaceProxyBeforeDeveloper(t *testing.T) {
	items := settingItems("general", settingsData{HttpProxyEnabled: true, HttpProxyURL: "http://localhost:7890", DeveloperAPIEnabled: true})
	if len(items) < 4 || items[len(items)-2].key != "DeveloperAPIEnabled" || items[len(items)-1].key != "DeveloperAPIPort" {
		t.Fatal("general settings should end with the developer switch and port")
	}
	enabled := items[len(items)-4]
	url := items[len(items)-3]
	if enabled.key != "HttpProxyEnabled" || enabled.value != "true" {
		t.Fatalf("general proxy switch = %+v, want HttpProxyEnabled=true before Developer", enabled)
	}
	if url.key != "HttpProxyUrl" || url.value != "http://localhost:7890" || url.disabled {
		t.Fatalf("general proxy URL = %+v, want enabled HttpProxyUrl before Developer", url)
	}
	for _, item := range items {
		if item.key == "IgnoreHotkeysOnFullscreen" {
			t.Fatal("fullscreen hotkey switch should live on the Hotkey page")
		}
		if item.key == "LangCode" {
			t.Fatal("language should live on the UI page")
		}
	}
}

func TestUISettingsStartWithLanguage(t *testing.T) {
	items := settingItems("appearance", settingsData{LangCode: "zh_CN"})
	if len(items) == 0 || items[0].key != "LangCode" || items[0].value != "zh_CN" {
		t.Fatalf("appearance first item = %+v, want LangCode=zh_CN", items)
	}
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{"ui_general_section_language": "Language"}}})
	if got := app.settingsSectionLabel("appearance", "LangCode"); got != "Language" {
		t.Fatalf("appearance language section = %q, want Language", got)
	}
}

// Start Page controls Homepage sub-settings on General while Appearance keeps the search result picker.
func TestHomepageResultCountPicker(t *testing.T) {
	app := New(false, widgetPreviewTestServices{widgets: &paginatedWidgetFixture{}})
	t.Cleanup(app.cancel)
	snapshot := app.settingsSnapshot()
	snapshot.tab = "general"
	snapshot.general.Data.StartPage = "homepage"
	snapshot.general.Data.MaxResultCount = 15
	snapshot.general.Data.HomepageMaxResultCount = 1
	for _, show := range []bool{true, false} {
		snapshot.general.Data.ShowHomepageResults = show
		items := settingItemsForSnapshot(snapshot)
		for _, item := range items {
			if item.key == "HomepageMaxResultCount" {
				var values []string
				for _, choice := range item.choices {
					values = append(values, choice.value)
				}
				if got := strings.Join(values, ","); got != "1,2,3,4,5,6,7,8,9,10" {
					t.Fatalf("homepage result count choices = %s", got)
				}
			}
		}
		page := app.buildSettingsPage(snapshot, items, 800, 600, 1)
		if _, visible := findSemantics(page, "widget-enable"); !visible {
			t.Fatalf("show=%v: widget enable switch missing under General Homepage", show)
		}
		if _, visible := findSemantics(page, "setting-switch-ShowHomepageResults"); !visible {
			t.Fatalf("show=%v: ShowHomepageResults switch missing under General Homepage", show)
		}
		home, visible := findSemantics(page, "setting-choice-HomepageMaxResultCount")
		if visible != show || (visible && home.Value != "1") {
			t.Fatalf("show=%v: homepage picker visible=%v value=%q", show, visible, home.Value)
		}
	}

	// Blank Page hides all nested Homepage settings.
	snapshot.general.Data.StartPage = "blank"
	snapshot.general.Data.ShowHomepageResults = true
	blankItems := settingItemsForSnapshot(snapshot)
	blankPage := app.buildSettingsPage(snapshot, blankItems, 800, 600, 1)
	for _, hiddenID := range []string{"widget-enable", "widget-settings-manage", "setting-switch-ShowHomepageResults", "setting-choice-HomepageMaxResultCount"} {
		if _, visible := findSemantics(blankPage, hiddenID); visible {
			t.Fatalf("Blank Page unexpectedly rendered %q", hiddenID)
		}
	}

	// Appearance retains MaxResultCount and no longer hosts Homepage settings.
	appearanceSnapshot := snapshot
	appearanceSnapshot.tab = "appearance"
	appearanceSnapshot.general.Data.StartPage = "homepage"
	appearanceItems := settingItemsForSnapshot(appearanceSnapshot)
	appearancePage := app.buildSettingsPage(appearanceSnapshot, appearanceItems, 800, 600, 1)
	global, visible := findSemantics(appearancePage, "setting-choice-MaxResultCount")
	if !visible || global.Value != "15" {
		t.Fatalf("appearance global picker visible=%v value=%q, want true/15", visible, global.Value)
	}
	for _, movedID := range []string{"widget-enable", "setting-switch-ShowHomepageResults", "setting-choice-HomepageMaxResultCount"} {
		if _, found := findSemantics(appearancePage, movedID); found {
			t.Fatalf("Appearance page still rendered moved Homepage control %q", movedID)
		}
	}

	// Both canonical and legacy widget routes resolve to General.
	for _, path := range []string{"/general/widgets", "/appearance/widgets"} {
		if tab := settingTabForPath(path); tab != "general" {
			t.Fatalf("settingTabForPath(%q) = %q, want general", path, tab)
		}
	}
}

func TestSettingsSectionLabelMatchesFlutterGrouping(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{"ui_update_section_updates": "Updates"}}})

	app.language.translations["ui_network"] = "Network"
	if got := app.settingsSectionLabel("general", "HttpProxyEnabled"); got != "Network" {
		t.Fatalf("general proxy section label = %q, want Network", got)
	}
	if got := app.settingsSectionLabel("debug", "ShowScoreTail"); got != "" {
		t.Fatalf("debug section label = %q, want no group header", got)
	}
	if got := app.settingsSectionLabel("updates", "EnableAutoUpdate"); got != "Updates" {
		t.Fatalf("updates section label = %q, want %q", got, "Updates")
	}
}

func TestHotkeySettingsQueryTablePrecedesSuggestions(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	form := newHotkeySettingsForm(settingsData{MainHotkey: "Alt+Space", SelectionHotkey: "Alt+Shift+Space", IsLinuxWaylandSession: false})
	app.hotkeySettings.showShortcuts(previewQueryShortcuts(app.language.translate))
	app.hotkeySettings.SetForm(&form)

	page := app.buildSettingsPage(settingsSnapshot{tab: "hotkey", hotkey: app.hotkeySettings.Snapshot(), palette: settingsPalette()}, nil, 800, 600, 1)
	container := page.(woxwidget.Container)
	scroll := container.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children

	for index, definition := range form.definitions {
		if definition.Type != "table" {
			continue
		}
		key := formFieldRowKey("settings-hotkey", index)
		at := slices.IndexFunc(rows, func(row woxwidget.Widget) bool {
			keyed, ok := row.(woxwidget.Keyed)
			return ok && keyed.Key == key
		})
		if at < 0 {
			t.Fatalf("missing %s", key)
		}
		field := rows[at].(woxwidget.Keyed).Child.(woxwidget.Container).Child.(woxwidget.Container)
		if field.Padding.Top != 0 || field.Padding.Bottom != woxcomponent.SettingsBlockGap {
			t.Fatalf("unexpected extra spacing around %s: %+v", key, field.Padding)
		}
		if definition.Value.Key == "QueryHotkeys" {
			if at+1 >= len(rows) {
				t.Fatal("missing shortcut suggestions")
			}
			if _, ok := findSemantics(rows[at+1], "query-shortcuts-disable"); !ok {
				t.Fatal("suggestions should immediately follow the query hotkey table")
			}
		}
	}
}

// Wheel input over a long query table must move the page, even when its columns overflow.
func TestQueryHotkeysScrollWithSettingsPage(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	data := settingsData{QueryHotkeys: make([]queryHotkeySetting, 20)}
	form := newHotkeySettingsForm(data)
	fields := snapshotFormFieldsLocked(&form)
	index := slices.IndexFunc(fields.definitions, func(d formDefinition) bool { return d.Value.Key == "QueryHotkeys" })
	if index < 0 {
		t.Fatal("missing query hotkey table")
	}
	for _, width := range []float32{480, 960} {
		callbacks := formFieldCallbacks{idPrefix: "hotkey-settings", settingsLayout: true, imageScale: 2}
		props := app.formTables.formTableFieldProps(fields, callbacks, settingsPalette(), index, fields.definitions[index], launcherview.SettingsPageContentWidth(width), 0)
		page := woxwidget.NewScrollController(0)
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return launcherview.SettingsPage(launcherview.SettingsPageProps{
				Width: width, Height: 400, ScrollController: page, Children: []woxwidget.Widget{launcherview.FormTableField(props)},
			})
		})
		host.AttachServices(formTableHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 400}, PixelSize: woxui.PixelSize{Width: int(width * 2), Height: 800}, Scale: 2})
		body, ok := host.BoundsForKey(woxwidget.Key(props.ID + "-columns-body"))
		if !ok || body.Height != 36*float32(len(data.QueryHotkeys)) {
			t.Errorf("width %v: expected all query rows in the page, got %+v", width, body)
		}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: body.X + 10, Y: body.Y + 10}, Scroll: woxui.Point{Y: -60}})
		if page.Offset() <= 0 {
			t.Errorf("width %v: table consumed vertical wheel input", width)
		}
		host.Dispose()
	}
}

// Exercise the retained page so a second rail click must also clear a previous scroll offset.
func TestHotkeyTabStartsAtTopAndRevealsExplicitTargets(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	defer app.settingsWindow.clearFlashLocked()
	app.settingsWindow.open = true
	app.settingsWindow.tab = "general"
	form := newHotkeySettingsForm(settingsData{})
	app.hotkeySettings.SetForm(&form)
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		snapshot := app.settingsSnapshot()
		return app.buildSettingsPage(snapshot, settingItemsForSnapshot(snapshot), frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	defer host.Dispose()
	host.AttachServices(formTableHostServices{})
	frame := func() {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 850, Height: 360}, PixelSize: woxui.PixelSize{Width: 1700, Height: 720}, Scale: 2})
	}
	visible := func(key woxwidget.Key) {
		t.Helper()
		// The first layout measures the target, the next frame applies its scroll offset.
		frame()
		frame()
		b, ok := host.BoundsForKey(key)
		if !ok || b.Y < woxcomponent.SettingsPageTopInset || b.Y+b.Height > 360-woxcomponent.SettingsPageBottomInset {
			t.Fatalf("expected %s in viewport, got %+v (found %v)", key, b, ok)
		}
	}
	tab := settingNavSpec{id: "hotkey", tab: "hotkey"}
	openAtTop := func() {
		t.Helper()
		app.selectSettingsNavItem(tab)
		visible(formFieldRowKey("settings-hotkey", 0))
		if offset := app.hotkeySettings.pageScroll.Offset(); offset != 0 {
			t.Fatalf("hotkey page opened at offset %v", offset)
		}
	}
	openAtTop()
	if !app.hotkeySettings.pageScroll.ScrollBy(160) {
		t.Fatal("expected a scrollable page")
	}
	frame()
	openAtTop()
	if !app.hotkeySettings.onHotkeySettingsKey(woxui.KeyEvent{Down: true, Key: woxui.KeyArrowDown}) || form.focused != 0 {
		t.Fatal("keyboard navigation should start at the first hotkey")
	}
	app.settingsSearch.activateSettingsSearchResult(settingsSearchResult{kind: settingsSearchSetting, tab: "hotkey", settingKey: "NavigationBindings"})
	visible("setting-row-NavigationBindings")
	openAtTop()
	if !app.hotkeySettings.onHotkeySettingsKey(woxui.KeyEvent{Down: true, Key: woxui.KeyArrowUp}) || form.focused != len(form.definitions)-1 {
		t.Fatal("up should wrap to the last hotkey")
	}
	visible(formFieldRowKey("settings-hotkey", form.focused))
	app.settingsSearch.activateSettingsSearchResult(settingsSearchResult{kind: settingsSearchSetting, tab: "hotkey", settingKey: "ActionPanelHotkey"})
	visible(formFieldRowKey("settings-hotkey", form.focused))
	app.selectSettingTab("general")
	frame()
	openAtTop()
}

func TestHotkeyNavigationSettingFollowsActionHotkey(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	form := newHotkeySettingsForm(settingsData{})
	app.hotkeySettings.SetForm(&form)
	items := settingItems("hotkey", settingsData{})
	page := app.buildSettingsPage(settingsSnapshot{tab: "hotkey", hotkey: app.hotkeySettings.Snapshot(), palette: settingsPalette()}, items, 800, 600, 1)
	scroll := page.(woxwidget.Container).Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children
	keys := map[string]woxwidget.Key{}
	for index, definition := range form.definitions {
		keys[definition.Value.Key] = formFieldRowKey("settings-hotkey", index)
	}
	positions := map[woxwidget.Key]int{}
	for index, row := range rows {
		if keyed, ok := row.(woxwidget.Keyed); ok {
			positions[keyed.Key] = index
		}
	}
	action, actionFound := positions[keys["ActionPanelHotkey"]]
	navigation, navigationFound := positions["setting-row-NavigationBindings"]
	if !actionFound || !navigationFound || navigation != action+1 {
		t.Fatalf("action row = %d (found %v), navigation row = %d (found %v)", action, actionFound, navigation, navigationFound)
	}
	if positions[keys["RefinementHotkey"]] <= navigation {
		t.Fatalf("refinement row = %d, want after navigation row %d", positions[keys["RefinementHotkey"]], navigation)
	}
	if positions[keys["PreviewToggleHotkey"]] <= positions[keys["RefinementHotkey"]] {
		t.Fatalf("preview toggle row = %d, want after refinement row %d", positions[keys["PreviewToggleHotkey"]], positions[keys["RefinementHotkey"]])
	}
	for _, key := range []string{"NavigationUpHotkey", "NavigationDownHotkey", "NavigationLeftHotkey", "NavigationRightHotkey"} {
		if _, found := keys[key]; found {
			t.Fatalf("custom navigation row %s should stay hidden when mode is off", key)
		}
	}
	for _, key := range []string{"MainHotkey", "SelectionHotkey", "QueryHotkeys", "ResultBindings"} {
		if position, found := positions[keys[key]]; !found || position >= action {
			t.Fatalf("global row %s at %d (found %v), want before in-app rows", key, position, found)
		}
	}
	if fullscreen, found := positions["setting-row-IgnoreHotkeysOnFullscreen"]; found && fullscreen >= action {
		t.Fatalf("fullscreen row = %d, want in global hotkeys before action row %d", fullscreen, action)
	}
}

func TestHotkeyCustomNavigationRowsAppearIndentedUnderNavigation(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	data := settingsData{NavigationBindings: setting.NavigationBindingModeCustom}
	form := newHotkeySettingsForm(data)
	app.hotkeySettings.SetForm(&form)
	items := settingItems("hotkey", data)
	page := app.buildSettingsPage(settingsSnapshot{tab: "hotkey", hotkey: app.hotkeySettings.Snapshot(), palette: settingsPalette()}, items, 800, 600, 1)
	scroll := page.(woxwidget.Container).Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children
	keys := map[string]woxwidget.Key{}
	for index, definition := range form.definitions {
		keys[definition.Value.Key] = formFieldRowKey("settings-hotkey", index)
	}
	positions := map[woxwidget.Key]int{}
	byKey := map[woxwidget.Key]woxwidget.Keyed{}
	for index, row := range rows {
		if keyed, ok := row.(woxwidget.Keyed); ok {
			positions[keyed.Key] = index
			byKey[keyed.Key] = keyed
		}
	}
	navigation := positions["setting-row-NavigationBindings"]
	refinement := positions[keys["RefinementHotkey"]]
	for offset, key := range []string{"NavigationUpHotkey", "NavigationDownHotkey", "NavigationLeftHotkey", "NavigationRightHotkey"} {
		rowKey, found := keys[key]
		if !found {
			t.Fatalf("missing custom navigation row %s", key)
		}
		pos := positions[rowKey]
		if pos != navigation+1+offset || pos >= refinement {
			t.Fatalf("%s position = %d, want %d before refinement %d", key, pos, navigation+1+offset, refinement)
		}
		target := byKey[rowKey].Child.(woxwidget.Container)
		nested := target.Child.(woxwidget.Container)
		if nested.Padding.Left != 16 {
			t.Fatalf("%s left indent = %v, want 16", key, nested.Padding.Left)
		}
	}
}

func TestNavigationChoiceDescriptionsAppearOnlyInMenu(t *testing.T) {
	app := bindTestApp(&App{})
	app.generalSettings.imageForTint = func(woxImage, *woxui.Color, int) *woxui.Image { return nil }
	item := app.generalSettings.localizedSettingItem(settingItems("hotkey", settingsData{NavigationBindings: "vim"})[0])
	if got := settingValueLabel(item); got != "Vim" || item.trailers[item.value] != "" {
		t.Fatalf("collapsed value = %q, trailing = %q", got, item.trailers[item.value])
	}
	widget := app.generalSettings.buildSettingChoicePickerOverlay(&settingChoicePickerSnapshot{item: item}, settingsPalette(), 800, 600, 1)
	props := widget.(woxwidget.Stateful).Widget.(launcherview.SettingsChoiceProps)
	for _, choice := range props.Choices {
		want := item.choiceDescriptions[choice.Value]
		if choice.Trailing != want {
			t.Fatalf("menu choice %q description = %q, want %q", choice.Label, choice.Trailing, want)
		}
	}
}

func TestGeneralSettingsTablesPrecedeNetwork(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	form := newGeneralQuerySettingsForm(settingsData{IsLinuxWaylandSession: false})
	app.generalSettings.SetForm(&form)

	page := app.buildSettingsPage(settingsSnapshot{tab: "general", general: app.generalSettings.Snapshot(), palette: settingsPalette()}, settingItems("general", settingsData{}), 800, 600, 1)
	container := page.(woxwidget.Container)
	scroll := container.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children

	var keys []woxwidget.Key
	for _, row := range rows {
		if keyed, ok := row.(woxwidget.Keyed); ok {
			keys = append(keys, keyed.Key)
		}
	}
	want := []woxwidget.Key{
		formFieldRowKey("settings-general", 0), formFieldRowKey("settings-general", 1),
		"setting-row-HttpProxyEnabled",
		"setting-row-DeveloperAPIEnabled",
	}
	if len(keys) < len(want) || !slices.Equal(keys[len(keys)-len(want):], want) {
		t.Fatalf("general page rows = %v, want query tables followed by Network and Developer", keys)
	}
}

// A new parent and its dependents need no page-specific search or section registrations.
func TestSettingConditionResolvesRows(t *testing.T) {
	rows := visibleSettingItems([]settingItem{
		{key: "Mode", value: "manual"},
		{key: "Interval", visibleWhen: settingEquals("Mode", "auto")},
		{key: "Target", visibleWhen: settingEquals("Mode", "manual")},
		{key: "Other"},
	})
	if len(rows) != 3 || rows[0].key != "Mode" || rows[1].key != "Target" || rows[2].key != "Other" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	if len(rows[0].hiddenChildren) != 1 || rows[0].hiddenChildren[0].key != "Interval" || rows[1].sectionKey() != "Mode" || rows[2].sectionRoot != "" {
		t.Fatal("condition did not assign search, indentation and section to the correct rows")
	}
}

// The display button participates in the same keyboard sequence as other visible rows.
func TestDependentDisplayKeyboardNavigation(t *testing.T) {
	app := New(false, nil)
	t.Cleanup(app.cancel)
	app.settingsWindow.tab = "appearance"
	opened := false
	app.generalSettings.openShowDisplayPicker = func() { opened = true }
	for _, position := range []string{"mouse_screen", "specific_screen"} {
		app.generalSettings.ApplyData(settingsData{ShowPosition: position})
		items := settingItemsForSnapshot(app.settingsSnapshot())
		app.settingsWindow.row = slices.IndexFunc(items, func(row settingItem) bool { return row.key == "ShowPosition" })
		app.generalSettings.moveSettingRow(1)
		if position == "specific_screen" {
			if items[app.settingsWindow.row].key != "ShowDisplay" {
				t.Fatal("navigation skipped the visible screen selector")
			}
			app.generalSettings.openOrActivateSetting()
			if !opened {
				t.Fatal("keyboard activation did not open the screen selector")
			}
			app.generalSettings.moveSettingRow(1)
		}
		if items[app.settingsWindow.row].key != "ShowTray" {
			t.Fatalf("unexpected row following display options for %s", position)
		}
	}
}

// Reopening a group must restore its saved choices and keep controls on the parent's right edge.
func TestGeneralAndAppearanceDependentRows(t *testing.T) {
	app := New(false, nil)
	t.Cleanup(app.cancel)
	app.generalSettings.ApplyShowDisplays(nil, nil)
	ref := glanceRef{PluginID: "sample", GlanceID: "status"}
	saved := map[string]string{
		"HttpProxyUrl": "http://localhost:7890", "DeveloperAPIPort": "34989",
		"PrimaryGlance": glanceRefJSON(ref), "HideGlanceIcon": "true",
	}
	for _, tab := range []string{"general", "appearance"} {
		snapshot := settingsSnapshot{tab: tab, palette: settingsPalette()}
		data := &snapshot.general.Data
		data.HttpProxyURL, data.DeveloperAPIPort = "http://localhost:7890", 34989
		data.PrimaryGlance, data.HideGlanceIcon = ref, true
		snapshot.general.ShowDisplaysLoaded = true
		host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
			return app.buildSettingsPage(snapshot, settingItemsForSnapshot(snapshot), frame.Size.Width, frame.Size.Height, frame.Scale)
		})
		host.AttachServices(formTableHostServices{})
		t.Cleanup(host.Dispose)
		for _, density := range []float32{1, 1.2} {
			snapshot.palette.DensityScale = density
			for _, enabled := range []bool{false, true, false, true} {
				data.HttpProxyEnabled, data.EnableGlance = enabled, enabled
				data.DeveloperAPIEnabled, data.DeveloperAPIActive = enabled, enabled
				data.ShowPosition = "mouse_screen"
				if enabled {
					data.ShowPosition = "specific_screen"
				}
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 800, Height: 1400}, PixelSize: woxui.PixelSize{Width: 1200, Height: 2100}, Scale: 1.5})
				check := func(parentKey, childKey string) {
					t.Helper()
					parent, found := host.BoundsForKey(woxwidget.Key("setting-row-" + parentKey))
					child, visible := host.BoundsForKey(woxwidget.Key("setting-row-" + childKey))
					if !found || visible != enabled {
						t.Fatalf("%s visible=%v, %s visible=%v with parent enabled=%v", parentKey, found, childKey, visible, enabled)
					}
					if visible && (child.Y <= parent.Y || child.X != parent.X+snapshot.palette.Scaled(woxcomponent.SettingsNestedIndent) || child.X+child.Width != parent.X+parent.Width) {
						t.Fatalf("%s misplaced: parent=%v child=%v", childKey, parent, child)
					}
				}
				if tab == "general" {
					check("HttpProxyEnabled", "HttpProxyUrl")
					check("DeveloperAPIEnabled", "DeveloperAPIPort")
					check("DeveloperAPIEnabled", "DeveloperAPIToken")
				} else {
					check("ShowPosition", "ShowDisplay")
					check("EnableGlance", "PrimaryGlance")
					check("EnableGlance", "HideGlanceIcon")
				}
				for _, item := range settingItemsForSnapshot(snapshot) {
					if value, ok := saved[item.key]; ok && (!enabled || item.value != value || item.disabled) {
						t.Fatalf("unexpected %s state with parent enabled=%v: %+v", item.key, enabled, item)
					}
				}
			}
		}
	}
}

func TestSettingsTitleBarUsesFixedWindowTitle(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.language.translations["ui_settings_window_title"] = "Wox Settings"
	titleBar := app.buildSettingsTitleBar(settingsSnapshot{tab: "general"}, 1200, 240, true, 1).(woxwidget.Stateful)
	props := titleBar.Widget.(launcherview.SettingsTitleBarProps)

	if props.Title != "Wox Settings" {
		t.Fatalf("settings title bar title = %q, want fixed window title", props.Title)
	}
	if !props.Active {
		t.Fatal("settings title bar should receive the host window focus state")
	}
}

// A failed bind exposes the port for recovery, but never exposes credentials.
func TestGeneralDeveloperSettings(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{"ui_general_section_developer": "Developer"}}})
	for _, tc := range []struct {
		data                settingsData
		feedback            string
		wantPort, wantToken bool
	}{
		{},
		{feedback: "ui_dev_error", wantPort: true},
		{data: settingsData{DeveloperAPIEnabled: true}, wantPort: true},
		{data: settingsData{DeveloperAPIEnabled: true, DeveloperAPIActive: true}, wantPort: true, wantToken: true},
		{data: settingsData{EnablePrivacyMode: true}, feedback: "ui_dev_error"},
		{data: settingsData{EnablePrivacyMode: true, DeveloperAPIEnabled: true, DeveloperAPIActive: true}},
		{data: settingsData{DeveloperAPIActive: true}},
	} {
		tc.data.DeveloperAPIPort = 34989
		snapshot := settingsSnapshot{tab: "general", general: generalSettingsSnapshot{Data: tc.data, DeveloperFeedback: tc.feedback}}
		found := map[string]settingItem{}
		for _, item := range settingItemsForSnapshot(snapshot) {
			if strings.HasPrefix(item.key, "DeveloperAPI") {
				if app.settingsSectionLabel("general", item.sectionKey()) != "Developer" {
					t.Fatalf("incorrect group: %s", item.key)
				}
				found[item.key] = item
			} else if len(found) > 0 {
				t.Fatalf("unexpected row after Developer: %s", item.key)
			}
		}
		if toggle, ok := found["DeveloperAPIEnabled"]; !ok || toggle.disabled != tc.data.EnablePrivacyMode {
			t.Fatal("unexpected developer switch state")
		}
		if port, ok := found["DeveloperAPIPort"]; ok != tc.wantPort || ok && (port.value != "34989" || !port.text || port.disabled) {
			t.Fatalf("port visible = %v, want %v, item = %+v", ok, tc.wantPort, port)
		}
		if _, ok := found["DeveloperAPIToken"]; ok != tc.wantToken {
			t.Fatalf("token row visible = %v, want %v", ok, tc.wantToken)
		}
		if len(found) > 3 {
			t.Fatal("token controls must share a single row")
		}
	}
}

// Keep built-in Settings descriptions uniform by disallowing trailing periods across locales.
func TestSettingsDescriptionsHaveNoTrailingPeriod(t *testing.T) {
	hasTrailingPeriod := func(value string) bool {
		trimmed := strings.TrimRight(value, " ")
		if strings.HasSuffix(trimmed, "...") || strings.HasSuffix(trimmed, "…") {
			return false
		}
		return strings.HasSuffix(trimmed, ".") || strings.HasSuffix(trimmed, "。") || strings.HasSuffix(trimmed, "۔")
	}

	tabs := []string{"general", "appearance", "hotkey", "runtime", "processes", "debug", "updates", "privacy"}
	data := settingsData{
		StartPage:               string(setting.StartPageHomepage),
		ShowHomepageResults:     true,
		HttpProxyEnabled:        true,
		DeveloperAPIEnabled:     true,
		DeveloperAPIActive:      true,
		NavigationBindings:      setting.NavigationBindingModeCustom,
		ShowPerformanceTail:     true,
		EnableOfflineMode:       false,
		EnableAutoUpdate:        true,
		ShowPosition:            string(setting.PositionTypeSpecificScreen),
		SelectionQuerySupported: true,
		TrayQuerySupported:      true,
	}

	for _, tab := range tabs {
		for _, item := range settingItems(tab, data) {
			if hasTrailingPeriod(item.description) {
				t.Errorf("fallback description for %s.%s ends with period: %q", tab, item.key, item.description)
			}
		}
	}

	catalogs := map[string]map[string]string{}
	embeddedEntries, err := resource.LangFS.ReadDir("lang")
	if err != nil {
		t.Fatalf("read embedded lang dir: %v", err)
	}
	for _, entry := range embeddedEntries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := resource.LangFS.ReadFile("lang/" + entry.Name())
		if err != nil {
			t.Fatalf("read embedded %s: %v", entry.Name(), err)
		}
		var translations map[string]string
		if err := json.Unmarshal(raw, &translations); err != nil {
			t.Fatalf("unmarshal embedded %s: %v", entry.Name(), err)
		}
		catalogs[entry.Name()] = translations
	}
	if downloadablePaths, err := filepath.Glob(filepath.Join("..", "..", "..", "lang", "*.json")); err == nil {
		for _, path := range downloadablePaths {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			var translations map[string]string
			if err := json.Unmarshal(raw, &translations); err != nil {
				t.Fatalf("unmarshal %s: %v", path, err)
			}
			catalogs[filepath.Base(path)] = translations
		}
	}

	extraKeys := []string{
		"ui_widget_enable_tips",
		"ui_widget_frequency",
		"ui_widget_empty_layout",
		"ui_widget_library_full_hint",
		"ui_show_position_screen_tips",
		"ui_ai_description",
		"ui_data_description",
		"ui_data_config_location_tips",
		"ui_data_backup_auto_tips",
		"ui_data_backup_retention",
		"ui_data_log_level_tips",
		"ui_data_log_clear_tips",
		"ui_cloud_sync_description",
		"ui_runtime_settings_description",
		"ui_runtime_executable_help",
		"ui_runtime_processes_description",
		"ui_privacy_description",
		"ui_privacy_mode_description",
		"ui_offline_description",
		"ui_offline_paused",
		"ui_privacy_anonymous_stats_description",
		"ui_about_description",
		"ui_dev_rotate_tips",
		"ui_hotkey_ignore_fullscreen_unavailable",
		"ui_selection_hotkey_wayland_tips",
	}

	forms := []formFieldsState{
		newHotkeySettingsForm(data),
		newGeneralQuerySettingsForm(data),
		newAISettingsForm(data),
	}

	for name, translations := range catalogs {
		app := bindTestApp(&App{language: languageCatalog{translations: translations}})
		for _, tab := range tabs {
			if desc := app.settingsPageDescription(tab); hasTrailingPeriod(desc) {
				t.Errorf("%s page description for %s ends with period: %q", name, tab, desc)
			}
			for _, item := range settingItems(tab, data) {
				localized := app.generalSettings.localizedSettingItem(item)
				if hasTrailingPeriod(localized.description) {
					t.Errorf("%s setting %s.%s description ends with period: %q", name, tab, item.key, localized.description)
				}
				for _, choice := range localized.choices {
					if tip := app.generalSettings.localizedSettingChoiceTooltip(item.key, choice); hasTrailingPeriod(tip) {
						t.Errorf("%s setting %s.%s choice %q tooltip ends with period: %q", name, tab, item.key, choice.value, tip)
					}
				}
			}
		}
		for _, form := range forms {
			for _, def := range form.definitions {
				if tip := app.language.translate(def.Value.Tooltip); hasTrailingPeriod(tip) {
					t.Errorf("%s form %s tooltip ends with period: %q", name, def.Value.Key, tip)
				}
				for _, col := range def.Value.Columns {
					if tip := app.language.translate(col.Tooltip); hasTrailingPeriod(tip) {
						t.Errorf("%s form %s.%s tooltip ends with period: %q", name, def.Value.Key, col.Key, tip)
					}
				}
			}
		}
		for _, key := range extraKeys {
			if value := app.language.translate("i18n:" + key); hasTrailingPeriod(value) {
				t.Errorf("%s key %s ends with period: %q", name, key, value)
			}
		}
	}
}

// Settings search must not point at a diagnostic row hidden by the master switch.
func TestDebugPerformanceTailSearch(t *testing.T) {
	app := bindTestApp(&App{})
	snapshot := settingsSnapshot{isDev: true}
	snapshot.search.Query.Text = "ShowPerformanceTailBatch"
	for _, enabled := range []bool{false, true, false} {
		snapshot.general.Data.ShowPerformanceTail = enabled
		results := app.settingsSearch.settingsSearchResults(snapshot)
		want := "ShowPerformanceTail"
		if enabled {
			want = "ShowPerformanceTailBatch"
		}
		if len(results) == 0 || results[0].tab != "debug" || results[0].settingKey != want {
			t.Fatalf("performance tails enabled=%v: expected %s, got %v", enabled, want, results)
		}
	}
}

// Performance diagnostics follow their parent without resetting individual choices.
func TestDebugPerformanceTailSettings(t *testing.T) {
	app := bindTestApp(&App{})
	snapshot := settingsSnapshot{tab: "debug", isDev: true, palette: settingsPalette()}
	data := &snapshot.general.Data
	data.ShowPerformanceTailBatch = true
	data.ShowPerformanceTailBackendPrepared = true
	choices := map[string]string{
		"ShowPerformanceTailBatch": "true", "ShowPerformanceTailPluginQuery": "false",
		"ShowPerformanceTailBackendPrepared": "true", "ShowPerformanceTailUiReceived": "false",
	}
	for _, density := range []float32{.9, 1, 1.1, 1.2} {
		snapshot.palette.DensityScale = density
		for _, scale := range []float32{1, 1.5, 2} {
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
				return app.buildSettingsPage(snapshot, settingItemsForSnapshot(snapshot), 900, 900, scale)
			})
			host.AttachServices(formTableHostServices{})
			for _, enabled := range []bool{false, true, false, true} {
				data.ShowPerformanceTail = enabled
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 900}, PixelSize: woxui.PixelSize{Width: int(900 * scale), Height: int(900 * scale)}, Scale: scale})
				parent, parentOK := host.BoundsForKey("setting-row-ShowPerformanceTail")
				toggle, toggleOK := host.BoundsForKey("setting-switch-ShowPerformanceTail")
				next, nextOK := host.BoundsForKey("setting-row-DebugHolidayDecoration")
				if !parentOK || !toggleOK || !nextOK || next.X != parent.X {
					t.Fatal("missing performance switch or misaligned preview after it")
				}
				items := settingItemsForSnapshot(snapshot)
				for key, want := range choices {
					row, visible := host.BoundsForKey(woxwidget.Key("setting-row-" + key))
					control, present := host.BoundsForKey(woxwidget.Key("setting-switch-" + key))
					index := slices.IndexFunc(items, func(item settingItem) bool { return item.key == key })
					if visible != enabled || present != enabled || (index >= 0) != enabled {
						t.Fatalf("%s visibility disagrees with parent %v", key, enabled)
					}
					if !enabled {
						continue
					}
					if items[index].disabled || items[index].value != want {
						t.Fatalf("%s lost its stored choice", key)
					}
					if row.X != parent.X+snapshot.palette.Scaled(woxcomponent.SettingsNestedIndent) || control.X != toggle.X || row.Y <= parent.Y || row.Y >= next.Y {
						t.Fatalf("%s misplaced at density %g scale %g: parent=%v row=%v toggle=%v control=%v", key, density, scale, parent, row, toggle, control)
					}
				}
			}
			host.Dispose()
		}
	}
}

// The result limit depends on two settings but aligns with the other homepage rows.
func TestHomepageSettingsUseSingleIndent(t *testing.T) {
	app := New(false, widgetPreviewTestServices{widgets: &paginatedWidgetFixture{}})
	t.Cleanup(app.cancel)
	snapshot := app.settingsSnapshot()
	snapshot.tab = "general"
	snapshot.general.Data.StartPage = "homepage"
	snapshot.general.Data.ShowHomepageResults = true
	for _, density := range []float32{.9, 1, 1.2} {
		snapshot.palette.DensityScale = density
		host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
			return app.buildSettingsPage(snapshot, settingItemsForSnapshot(snapshot), frame.Size.Width, frame.Size.Height, frame.Scale)
		})
		t.Cleanup(host.Dispose)
		host.AttachServices(formTableHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 800, Height: 1200}, PixelSize: woxui.PixelSize{Width: 1200, Height: 1800}, Scale: 1.5})
		parent, ok := host.BoundsForKey("setting-row-StartPage")
		if !ok {
			t.Fatal("missing Start Page")
		}
		for _, key := range []woxwidget.Key{"HomepageWidgets", "ShowHomepageResults", "HomepageMaxResultCount"} {
			child, found := host.BoundsForKey("setting-row-" + key)
			if !found || child.X != parent.X+snapshot.palette.Scaled(woxcomponent.SettingsNestedIndent) || child.X+child.Width != parent.X+parent.Width {
				t.Fatalf("density %g: %s must have one indent and share the right edge: parent=%+v child=%+v", density, key, parent, child)
			}
		}
	}
}

// The default General viewport should include both homepage controls without scrolling.
func TestGeneralHomepageSettingsFitDefaultViewport(t *testing.T) {
	for _, lang := range []string{"en_US", "zh_CN"} {
		t.Run(lang, func(t *testing.T) {
			app := New(false, widgetPreviewTestServices{widgets: &paginatedWidgetFixture{}})
			t.Cleanup(app.cancel)
			raw, err := resource.LangFS.ReadFile("lang/" + lang + ".json")
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &app.language.translations); err != nil {
				t.Fatal(err)
			}
			snapshot := app.settingsSnapshot()
			snapshot.tab = "general"
			snapshot.general.Data.StartPage = "homepage"
			snapshot.general.Data.LaunchMode = "continue"
			width := settingsWindowWidth - woxcomponent.SettingsRailWidth(settingsWindowWidth)
			height := settingsWindowHeight - launcherview.SettingsPageTop("darwin")
			page := app.buildSettingsPage(snapshot, settingItemsForSnapshot(snapshot), width, height, 2).(woxwidget.Container)
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return page })
			host.AttachServices(formTableHostServices{})
			t.Cleanup(host.Dispose)
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: height}, PixelSize: woxui.PixelSize{Width: int(width * 2), Height: int(height * 2)}, Scale: 2})
			card, cardOK := host.BoundsForKey(launcherview.StartPageOptionKey("homepage"))
			manage, manageOK := host.BoundsForKey("widget-settings-manage")
			frequent, frequentOK := host.BoundsForKey("setting-row-ShowHomepageResults")
			if !cardOK || !manageOK || !frequentOK || manage.Y < card.Y+card.Height || frequent.Y < manage.Y+manage.Height || frequent.Y+frequent.Height > height-page.Padding.Bottom {
				t.Fatalf("homepage controls do not fit: card=%+v manage=%+v frequent=%+v", card, manage, frequent)
			}
		})
	}
}
